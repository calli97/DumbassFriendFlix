import { IsNotEmpty, IsString, MaxLength } from 'class-validator';

export class CreateRoomDto {
  @IsString()
  @IsNotEmpty()
  @MaxLength(60)
  name: string;

  /** Game id, as listed by GET /games/catalog */
  @IsString()
  @IsNotEmpty()
  @MaxLength(64)
  game: string;
}
