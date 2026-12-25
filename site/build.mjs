// Builds the public demo into an auragika.com checkout: node site/build.mjs <checkout>
// Writes static/claude-live/ plus content-hashed files in static/js and static/css, which that
// site caches forever and only accepts with an integrity attribute.
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';

const root = path.resolve(import.meta.dirname, '..');
const out = process.argv[2];
if (!out || !fs.existsSync(path.join(out, 'static/_headers'))) {
  console.error('Usage: node site/build.mjs <auragika checkout>');
  process.exit(1);
}
const read = (f) => fs.readFileSync(path.join(root, f), 'utf8');

function asset(dir, name, ext, body) {
  const folder = path.join(out, 'static', dir);
  fs.mkdirSync(folder, { recursive: true });
  const mine = new RegExp(`^${name}\\.[0-9a-f]{64}\\.${ext}$`);
  for (const f of fs.readdirSync(folder)) if (mine.test(f)) fs.rmSync(path.join(folder, f)); // earlier builds of this file
  const hash = createHash('sha256').update(body);
  const file = `${name}.${hash.copy().digest('hex')}.${ext}`;
  fs.writeFileSync(path.join(folder, file), body);
  return { url: `/${dir}/${file}`, sri: `sha256-${hash.digest('base64')}` };
}

const theme = asset('js', 'claude-live-theme', 'js', read('web/theme.js'));
const js = asset('js', 'claude-live', 'js', ['site/demo.js', 'web/world.js', 'web/live.js'].map(read).join('\n'));
const css = asset('css', 'claude-live', 'css', ['web/auragika.css', 'web/live.css', 'site/demo.css'].map(read).join('\n'));

let html = read('web/index.html');
const swap = (from, to) => {
  if (html.split(from).length !== 2) throw new Error(`Expected exactly one: ${from}`);
  html = html.replace(from, () => to);
};
swap('<script src="theme.js"></script>', `<script src="${theme.url}" integrity="${theme.sri}"></script>`);
swap('<link rel="stylesheet" href="auragika.css">\n', '');
swap('<link rel="stylesheet" href="live.css">', `<link rel="stylesheet" href="${css.url}" integrity="${css.sri}">`);
swap('<script src="world.js" defer></script>\n', '');
swap('<script src="live.js" defer></script>', `<script src="${js.url}" integrity="${js.sri}" defer></script>`);
swap('<title>Claude Live</title>', `<title>Claude Live: watch your Claude Code sessions as a robot town</title>
<meta name="description" content="A free local page that turns every Claude Code session on your computer into a robot in a small town. See who is working, who is finished and who needs you.">
<link rel="canonical" href="https://auragika.com/claude-live/">`);
swap('<link rel="icon" href="favicon.svg">', '<link rel="icon" href="/claude-live/favicon.svg">');
swap('<div class="brand"><img src="favicon.svg" width="32" height="32" alt="">Claude Live</div>', '<a class="brand" href="/"><img src="/claude-live/favicon.svg" width="32" height="32" alt=""><span>Claude Live <span class="by">by Auragika</span></span></a>');
swap('  <!-- demo -->\n', `  <div class="demo-note">
    <p><strong>This is a demo with made-up sessions.</strong> The real one runs on your own computer, reads your open Claude Code sessions and sends nothing anywhere.</p>
    <a class="btn btn-primary" href="https://github.com/auragika/claude-live" target="_blank" rel="noopener">Get it on GitHub<span class="sr-only"> (opens in a new tab)</span></a>
  </div>
`);
const dir = path.join(out, 'static/claude-live');
fs.mkdirSync(dir, { recursive: true });
fs.writeFileSync(path.join(dir, 'index.html'), html);
fs.copyFileSync(path.join(root, 'web/favicon.svg'), path.join(dir, 'favicon.svg'));
console.log(`Built ${dir}`);
