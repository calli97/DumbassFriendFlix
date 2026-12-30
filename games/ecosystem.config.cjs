// pm2 start games/ecosystem.config.cjs
module.exports = {
  apps: [
    {
      name: "magiosflix-games",
      cwd: __dirname,
      script: "server/bin/games",
      interpreter: "none",
      // GAMES_SECRET and GAMES_PORT come from the platform's own .env
      args: "-env ../server/.env -catalog catalog -data data",
      kill_timeout: 5000,
    },
  ],
};
