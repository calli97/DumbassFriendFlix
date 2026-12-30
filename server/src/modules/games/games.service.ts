import { HttpException, Injectable, Logger, ServiceUnavailableException } from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import * as http from 'http';
import { AuthenticatedUser } from '../auth/interfaces/jwt-payload.interface';
import { RoleName } from '../users/enums/role-name.enum';

/**
 * Talks to the games service (games/server), which only listens on localhost.
 * It trusts whoever knows GAMES_SECRET to say which user is asking, so users
 * must be authenticated here before calling it.
 */
@Injectable()
export class GamesService {
  private readonly logger = new Logger(GamesService.name);
  private readonly secret: string;
  private readonly port: number;

  constructor(configService: ConfigService) {
    this.secret = configService.get<string>('GAMES_SECRET', '');
    this.port = Number(configService.get('GAMES_PORT') || 3100);
    if (!this.secret) {
      this.logger.warn('GAMES_SECRET is not defined: the games section will not work');
    }
  }

  /** Starts a request to the games service. The caller handles 'error'. */
  open(method: string, path: string, headers: http.OutgoingHttpHeaders, user?: AuthenticatedUser): http.ClientRequest {
    return http.request({
      host: '127.0.0.1',
      port: this.port,
      method,
      path,
      headers: {
        ...headers,
        'X-Games-Secret': this.secret,
        ...(user && {
          'X-Games-User-Id': String(user.sub),
          'X-Games-User-Name': encodeURIComponent(user.username),
          'X-Games-User-Admin': user.roles.includes(RoleName.ADMIN) ? '1' : '0',
        }),
      },
    });
  }

  /** JSON request on behalf of a user. */
  call<T>(method: string, path: string, user: AuthenticatedUser, body?: unknown): Promise<T> {
    return new Promise<T>((resolve, reject) => {
      const payload = body === undefined ? undefined : JSON.stringify(body);
      const headers = payload
        ? { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(payload) }
        : {};
      const fail = (err: Error) => reject(this.unavailable(err));

      const req = this.open(method, path, headers, user);
      req.setTimeout(10_000, () => req.destroy(new Error('timeout')));
      req.on('error', fail);
      req.on('response', (res) => {
        const chunks: Buffer[] = [];
        res.on('data', (chunk) => chunks.push(chunk));
        res.on('error', fail);
        res.on('end', () => {
          try {
            const text = Buffer.concat(chunks).toString('utf8');
            const data = text ? JSON.parse(text) : undefined;
            const status = res.statusCode ?? 500;
            if (status < 400) resolve(data);
            else reject(new HttpException(data?.message ?? 'Request failed', status));
          } catch (err) {
            fail(err as Error);
          }
        });
      });
      req.end(payload);
    });
  }

  unavailable(err: Error): HttpException {
    this.logger.error(`Games service not reachable: ${err.message}`);
    return new ServiceUnavailableException('Games are not available right now');
  }
}
