import { Body, Controller, Delete, Get, HttpCode, HttpStatus, Param, ParseIntPipe, Post, Req, Res, UseGuards } from '@nestjs/common';
import { Request, Response } from 'express';
import { JwtAuthGuard } from '../../common/guards/jwt-auth.guard';
import { CurrentUser } from '../../common/decorators/current-user.decorator';
import { AuthenticatedUser } from '../auth/interfaces/jwt-payload.interface';
import { CreateRoomDto } from './dto/create-room.dto';
import { GamesService } from './games.service';

const FORWARDED_HEADERS = ['range', 'if-range', 'if-none-match', 'if-modified-since'];

// Room sockets (GET /games/rooms/:id/ws) are handled in games-socket.service.ts
@Controller('games')
export class GamesController {
  constructor(private readonly gamesService: GamesService) {}

  @Get('catalog')
  @UseGuards(JwtAuthGuard)
  catalog(@CurrentUser() user: AuthenticatedUser): Promise<unknown> {
    return this.gamesService.call('GET', '/catalog', user);
  }

  @Get('rooms')
  @UseGuards(JwtAuthGuard)
  rooms(@CurrentUser() user: AuthenticatedUser): Promise<unknown> {
    return this.gamesService.call('GET', '/rooms', user);
  }

  @Post('rooms')
  @UseGuards(JwtAuthGuard)
  @HttpCode(HttpStatus.CREATED)
  createRoom(@Body() dto: CreateRoomDto, @CurrentUser() user: AuthenticatedUser): Promise<{ id: string }> {
    return this.gamesService.call('POST', '/rooms', user, dto);
  }

  @Delete('rooms/:id')
  @UseGuards(JwtAuthGuard)
  @HttpCode(HttpStatus.NO_CONTENT)
  closeRoom(@Param('id') id: string, @CurrentUser() user: AuthenticatedUser): Promise<void> {
    return this.gamesService.call('DELETE', `/rooms/${encodeURIComponent(id)}`, user);
  }

  @Get('saves')
  @UseGuards(JwtAuthGuard)
  saves(@CurrentUser() user: AuthenticatedUser): Promise<unknown> {
    return this.gamesService.call('GET', '/saves', user);
  }

  @Delete('saves/:id')
  @UseGuards(JwtAuthGuard)
  @HttpCode(HttpStatus.NO_CONTENT)
  deleteSave(@Param('id', ParseIntPipe) id: number, @CurrentUser() user: AuthenticatedUser): Promise<void> {
    return this.gamesService.call('DELETE', `/saves/${id}`, user);
  }

  /**
   * Static files of a game's page. Public: the sandboxed iframe that loads them
   * has no session, and they hold nothing about any match.
   */
  @Get('play/*')
  play(@Req() req: Request, @Res() res: Response): void {
    const path = req.originalUrl.slice(req.originalUrl.indexOf('/play/'));
    const headers = Object.fromEntries(
      FORWARDED_HEADERS.filter((h) => req.headers[h]).map((h) => [h, req.headers[h]]),
    );
    const upstream = this.gamesService.open('GET', path, headers);
    upstream.on('response', (file) => {
      res.writeHead(file.statusCode ?? 502, file.headers);
      file.pipe(res);
      file.on('error', () => res.destroy());
    });
    upstream.on('error', (err) => {
      if (res.headersSent) {
        res.destroy();
        return;
      }
      const error = this.gamesService.unavailable(err);
      res.status(error.getStatus()).json(error.getResponse());
    });
    res.on('close', () => upstream.destroy());
    upstream.end();
  }
}
