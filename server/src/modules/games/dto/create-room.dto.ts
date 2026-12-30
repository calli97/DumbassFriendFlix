import { IsInt, IsNotEmpty, IsPositive, IsString, MaxLength, ValidateIf } from 'class-validator';

export class CreateRoomDto {
  @IsString()
  @IsNotEmpty()
  @MaxLength(60)
  name: string;

  /** Game id, as listed by GET /games/catalog. Not needed with `save` */
  @ValidateIf((dto: CreateRoomDto) => dto.save === undefined)
  @IsString()
  @IsNotEmpty()
  @MaxLength(64)
  game?: string;

  /** Saved game to go on with, as listed by GET /games/saves */
  @ValidateIf((dto: CreateRoomDto) => dto.save !== undefined)
  @IsInt()
  @IsPositive()
  save?: number;
}
