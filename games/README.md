# Juegos

La sección **Games** de Magiosflix: cualquier usuario registrado arma una sala,
los demás la ven en la lista y entran. Puede haber muchas salas y partidas a la
vez. No hay invitaciones ni invitados: solo entra quien tiene usuario en la
plataforma.

## Cómo está armado

```
navegador ── /api/v1/games/* ──> server (NestJS) ── 127.0.0.1:3100 ──> games/server (Go)
                                 valida el usuario                     salas, reglas, partidas
```

| Carpeta | Qué es |
|---|---|
| `server/` | Servicio en Go. Corre las reglas de cada juego y guarda cada jugada en SQLite (`data/games.db`). Solo escucha en localhost. |
| `catalog/` | Un juego por carpeta. **Son los únicos que se pueden jugar**: no se instala nada desde la web. |
| `sdk/` | Las librerías con las que están hechos los juegos (copia de `boardgame-sdk`). |

El resto está en la plataforma: `server/src/modules/games` (la puerta de
entrada) y, en `client/src`, `pages/Game*`, `components/games` y `games/`.

## Ponerlo en marcha

Hace falta Node 20.19+ (o 22.12+) y [Go](https://go.dev/dl/) 1.26+ para compilar.

1. En `server/.env`, agregar un secreto propio (lo leen los dos procesos):

   ```env
   GAMES_SECRET=...        # openssl rand -hex 32
   GAMES_PORT=3100
   ```

2. Compilar y arrancar, desde la raíz del repo:

   ```bash
   npm run games:install
   npm run games:build
   npm run games:start     # pm2 start games/ecosystem.config.cjs
   pm2 save
   ```

3. Volver a compilar y reiniciar el server y el client de la plataforma.

Si hay un proxy adelante (nginx, Caddy…), tiene que dejar pasar WebSocket en
`/api/v1/games/`. En nginx:

```nginx
location /api/v1/games/ {
    proxy_pass http://127.0.0.1:3000;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_read_timeout 1h;
}
```

Con el proxy de Vite (`npm run dev` o `vite preview`) ya está configurado.

Para actualizar: `git pull`, `npm run games:install`, `npm run games:build` y
`pm2 restart magiosflix-games`. Las partidas en curso siguen donde estaban.

## Agregar o cambiar un juego

1. Copiar el juego a `catalog/<nombre>/` con su `boardgame.json`, `package.json`,
   `scripts/build.mjs` y `src/`. En `package.json`, las dependencias
   `@boardgames/*` van con la versión que hay en `sdk/`.
2. `npm install` en `games/` (actualiza `package-lock.json`).
3. `npm run games:build -- <nombre>` y `pm2 restart magiosflix-games`.

Al cambiar uno que ya está, subir `version` en `boardgame.json`:

- **patch** (0.5.1 → 0.5.2) si no cambian las reglas ni el estado guardado: las
  partidas en curso siguen.
- **minor** o **major** si cambian: esas partidas no se pueden seguir, y su sala
  pide elegir un juego de nuevo. Las partidas guardadas de ese juego tampoco.

## Reglas de las salas

- Quien crea la sala es el *host*: elige juego y opciones, empieza, termina la
  partida y puede sacar a un jugador desconectado si el juego lo permite. Puede
  pasarle el lugar a otro; si se va, al minuto cualquiera de la sala lo toma.
- Quien entra con la partida empezada mira. Cada uno recibe solo lo que puede ver.
- Hasta 5 salas por host. Las cierra el host o un ADMIN de la plataforma. Las
  vacías y sin partida en curso se borran solas a las 24 horas.
- A un usuario borrado de la plataforma se lo desconecta en menos de un minuto.

## Partidas guardadas

- *Save game* lo ven los jugadores y el host durante la partida. Hace una copia
  con nombre: nueva, o encima de otra del mismo juego.
- Es aparte de lo que se guarda solo en cada jugada, que es lo que permite volver
  a una sala abierta o reiniciar el servicio.
- Todos ven la lista. Seguir, sobrescribir o borrar una puede quien la jugó, quien
  la guardó o un ADMIN de la plataforma.
- Se sigue desde la lista (abre una sala nueva) o desde una sala, si es el host.
  Cada lugar queda para quien lo jugaba; el host puede liberarlo para otra persona.
- Seguir una partida no gasta la copia: queda como estaba hasta que alguien la
  sobrescriba o la borre.

## Desarrollo

```bash
npm run games:test                    # SDK y juegos
cd games/server && go test ./...      # servicio
cd games/catalog/<nombre> && npm run dev   # un juego solo, con un host de prueba
```
