import { Injectable, Logger, OnApplicationBootstrap } from '@nestjs/common';
import { HttpAdapterHost } from '@nestjs/core';
import { JwtService } from '@nestjs/jwt';
import { IncomingMessage, Server } from 'http';
import { Duplex } from 'stream';
import { JwtPayload } from '../auth/interfaces/jwt-payload.interface';
import { UsersService } from '../users/users.service';
import { GamesService } from './games.service';

const ROOM_SOCKET = /^\/api\/v1\/games(\/rooms\/[a-z0-9]+\/ws)$/;
const SUBPROTOCOL = 'magiosflix.games';
const RECHECK_MS = 60_000;

/**
 * Lets registered users into the room sockets and pipes them to the games
 * service. Browsers can't set headers on a WebSocket, so the token travels as a
 * second subprotocol: ['magiosflix.games', token]. Unlike a query param, that
 * stays out of access logs.
 */
@Injectable()
export class GamesSocketService implements OnApplicationBootstrap {
  private readonly logger = new Logger(GamesSocketService.name);

  constructor(
    private readonly adapterHost: HttpAdapterHost,
    private readonly jwtService: JwtService,
    private readonly usersService: UsersService,
    private readonly gamesService: GamesService,
  ) {}

  onApplicationBootstrap(): void {
    const server: Server = this.adapterHost.httpAdapter.getHttpServer();
    server.on('upgrade', (req: IncomingMessage, socket: Duplex, head: Buffer) => {
      socket.on('error', () => socket.destroy());
      this.connect(req, socket, head).catch((err) => {
        this.logger.error(`Room socket failed: ${err}`);
        refuse(socket, 500, 'Internal Server Error');
      });
    });
  }

  private async connect(req: IncomingMessage, socket: Duplex, head: Buffer): Promise<void> {
    const path = ROOM_SOCKET.exec((req.url ?? '').split('?')[0])?.[1];
    if (!path) return refuse(socket, 404, 'Not Found');

    const [protocol, token] = (req.headers['sec-websocket-protocol'] ?? '').split(',').map((p) => p.trim());
    const user = protocol === SUBPROTOCOL && token ? await this.authenticate(token) : null;
    if (!user) return refuse(socket, 401, 'Unauthorized');
    if (socket.destroyed) return;

    const upstream = this.gamesService.open(
      'GET',
      path,
      {
        Connection: 'Upgrade',
        Upgrade: 'websocket',
        'Sec-WebSocket-Version': req.headers['sec-websocket-version'],
        'Sec-WebSocket-Key': req.headers['sec-websocket-key'],
        'Sec-WebSocket-Protocol': SUBPROTOCOL,
      },
      user,
    );
    const abort = () => upstream.destroy();
    socket.once('close', abort);
    upstream.on('error', (err) => {
      if (socket.destroyed) return;
      this.gamesService.unavailable(err);
      refuse(socket, 503, 'Service Unavailable');
    });
    upstream.on('response', (res) => {
      res.resume();
      refuse(socket, res.statusCode ?? 502, res.statusMessage ?? '');
    });
    upstream.on('upgrade', (res, service, serviceHead) => {
      socket.off('close', abort);
      const headers = Object.entries(res.headers).map(([name, value]) => `${name}: ${value}\r\n`);
      socket.write(`HTTP/1.1 101 Switching Protocols\r\n${headers.join('')}\r\n`);
      if (serviceHead.length) socket.write(serviceHead);
      if (head.length) service.write(head);

      // A user deleted, or whose session expired, has to leave the table too
      const recheck = setInterval(async () => {
        const stillValid = await this.authenticate(token).catch(() => user);
        if (!stillValid) socket.destroy();
      }, RECHECK_MS);

      service.on('error', () => service.destroy());
      service.on('close', () => socket.destroy());
      socket.on('close', () => {
        clearInterval(recheck);
        service.destroy();
      });
      if (socket.destroyed) {
        clearInterval(recheck);
        service.destroy();
        return;
      }
      service.setNoDelay(true);
      service.pipe(socket);
      socket.pipe(service);
    });
    upstream.end();
  }

  /** Null if the token is not valid; throws if the database can't be asked. */
  private async authenticate(token: string): Promise<JwtPayload | null> {
    let payload: JwtPayload;
    try {
      payload = await this.jwtService.verifyAsync<JwtPayload>(token);
    } catch {
      return null;
    }
    if (!payload.sub || !payload.roles) return null;
    return (await this.usersService.isActive(payload.sub)) ? payload : null;
  }
}

function refuse(socket: Duplex, status: number, message: string): void {
  if (socket.destroyed) return;
  socket.end(`HTTP/1.1 ${status} ${message}\r\nConnection: close\r\nContent-Length: 0\r\n\r\n`);
}
