// Builds the SDK, every game in catalog/ and the Go service.
//   node build.mjs            everything
//   node build.mjs my-game    only that game (the SDK has to be built already)
import { spawn } from "node:child_process";
import { existsSync, readdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(fileURLToPath(import.meta.url));
const run = (cmd, args, cwd) =>
  new Promise((ok, fail) =>
    spawn(cmd, args, { cwd, stdio: "inherit" })
      .on("error", (e) => fail(e.code === "ENOENT" ? new Error(`"${cmd}" is not installed`) : e))
      .on("exit", (code) => (code === 0 ? ok() : fail(new Error(`${cmd} ${args.join(" ")} failed in ${cwd}`)))),
  );
const only = process.argv[2];

const games = readdirSync(join(root, "catalog")).filter((g) => existsSync(join(root, "catalog", g, "boardgame.json")));
if (only && !games.includes(only)) {
  console.error(`there is no game "${only}" in games/catalog (there are: ${games.join(", ")})`);
  process.exit(1);
}
const build = (dir) => run("npm", ["run", "build"], join(root, dir));
try {
  // The SDK goes in dependency order; games and service don't depend on each other.
  if (!only) for (const p of ["protocol", "logic", "testing", "react"]) await build(`sdk/${p}`);
  await Promise.all([
    ...(only ? [only] : games).map((g) => build(`catalog/${g}`)),
    ...(only ? [] : [run("go", ["build", "-trimpath", "-o", join("bin", "games"), "."], join(root, "server"))]),
  ]);
} catch (e) {
  console.error(e.message);
  process.exit(1);
}
console.log("games built");
