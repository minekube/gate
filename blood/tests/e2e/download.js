// node download.js GATE PORT : how the proxy finds, downloads and checks a native program, with a mirror and a made-up vialite or Vivianite
const fs = require('fs'); const http = require('http'); const { createHash } = require('crypto'); const { spawn } = require('child_process')
const [gate, base] = [process.argv[2], +process.argv[3]]; const H = '127.0.0.8'
const dir = `${__dirname}/run/download`; fs.rmSync(dir, { recursive: true, force: true }); fs.mkdirSync(dir, { recursive: true })
const program = '#!/bin/sh\necho "made-up vialite $1"\nexec sleep 60\n'; const sum = createHash('sha256').update(program).digest('hex')
const file = `vialite-${process.platform}-${process.arch === 'arm64' ? 'arm64' : 'amd64'}`
const mirror = (port, tag, bytes) => { const got = []; http.createServer((q, r) => { got.push(q.url); const body = q.url === '/latest' ? tag && JSON.stringify({ tag_name: tag }) : q.url.endsWith('/checksums.txt') ? `${sum}  ${file}\n` : q.url.endsWith('/' + file) ? bytes : ''; r.writeHead(body ? 200 : 404); r.end(body || '') }).listen(port, H); return got }
const good = mirror(base, 'v9.9.9', program), bad = mirror(base + 1, 'v9.9.9', program + '#'), mute = mirror(base + 2, '', program)
// Vivianite has the layout of its releases on GitHub.
const vivianite = program.replace('vialite', 'vivianite'); const vsum = createHash('sha256').update(vivianite).digest('hex'); const vfile = file.replace('vialite', 'vivianite') + (process.platform === 'linux' ? '-musl' : ''); let online = true
http.createServer((q, r) => { const body = !online ? '' : { '/latest/download/versions.json': '{"version":"9.9.9","minecraft":"26.4.1"}', '/download/v9.9.9/SHA256SUMS': `${vsum}  ${vfile}\n`, [`/download/v9.9.9/${vfile}`]: vivianite }[q.url] || ''; r.writeHead(body ? 200 : 404); r.end(body) }).listen(base + 3, H)
const sleep = ms => new Promise(r => setTimeout(r, ms)); let port = base + 10; const ran = 'made-up vialite --config'
const all = []; process.on('exit', () => { for (const p of all) p.kill('SIGKILL') })
// Starts the proxy and answers its log, once all of `want` is in it. Waits for the end when the program is not to run.
async function run (name, via, want, cache = name, env = {}, last = ran) {
  const config = `${dir}/${name}.yml`; fs.writeFileSync(config, `config:\n  bind: ${H}:${port++}\n  onlineMode: false\n  servers: {a: ${H}:1}\n  try: [a]\n  via: {enabled: true, ${via.includes('engine:') ? '' : 'engine: vialite, '}${via}}\n`)
  const p = spawn(gate, [config], { env: { HOME: dir, PATH: '/usr/bin:/bin', TMPDIR: dir, XDG_CACHE_HOME: `${dir}/${cache}`, ...env } }); let out = '', code = null; all.push(p)
  for (const s of [p.stdout, p.stderr]) s.on('data', d => { out += d }); p.on('exit', c => { code = c })
  for (let i = 0; i < 400 && code === null && !(want.includes(last) && want.every(w => out.includes(w))); i++) await sleep(20)
  const ended = code; p.kill(); for (let i = 0; i < 200 && code === null; i++) await sleep(20)
  if (!want.every(w => out.includes(w)) || code === null) { console.log(`FAIL download ${name}: ended ${ended}\n   ${out.trim().split('\n').join('\n   ')}`); process.exit(1) }
  return ended
}
const need = (what, ok, more = '') => { if (!ok) { console.log(`FAIL download ${what} ${JSON.stringify(more)}`); process.exit(1) } }
(async () => {
  await sleep(300); const saved = c => `${dir}/${c}/vialite/v9.9.9/${sum}/${file}`; const binary = got => got.filter(u => u.endsWith('/' + file)).length
  await Promise.all([
    (async () => {
      const m = `mirror: 'http://${H}:${base}'`; await run('latest', m, [ran]); need('one download', binary(good) === 1 && good.includes(`/v9.9.9/${file}`), good)
      await run('again', m, [ran], 'latest'); need('no second download', binary(good) === 1, good)
      fs.appendFileSync(saved('latest'), 'x'); await run('damaged', m, [ran], 'latest'); need('download of a damaged file', binary(good) === 2 && fs.readFileSync(saved('latest'), 'utf8') === program, good)
    })(),
    (async () => { need('wrong checksum ends the proxy', await run('wrong', `mirror: 'http://${H}:${base + 1}'`, ['error starting via']) === 1); await sleep(50); need('nothing saved', !fs.existsSync(saved('wrong'))) })(),
    run('fallback', `mirror: 'http://${H}:${base + 2}'`, [ran, 'Taking v0.3.15, so set the version you want']).then(() => need('fallback', mute.includes(`/v0.3.15/${file}`), mute)),
    run('nolatest', `mirror: 'http://${H}:${base + 2}', version: latest`, ['error starting via']).then(c => need('no latest', c === 1, c)),
    run('offline', 'offline: true', ['downloads are off']).then(c => need('offline ends the proxy', c === 1, c)),
    (async () => { const own = `${dir}/own`; fs.writeFileSync(own, program, { mode: 0o755 }); await run('variable', 'offline: true', [ran], 'none', { VIALITE_BINARY: own }); await run('path', `offline: true, binaryPath: '${own}'`, [ran], 'none') })()
    ,(async () => {
      const ran = 'made-up vivianite --config'; const m = `engine: auto, mirror: 'http://${H}:${base + 3}'`
      await run('viv', m, [ran, 'translates up to Minecraft 26.4.1'], 'viv', {}, ran); online = false
      await run('viv-kept', m, [ran, 'Using vivianite 9.9.9 from before'], 'viv', {}, ran)
      await run('viv-offline', 'engine: auto, offline: true', [ran], 'viv', {}, ran)
      await run('viv-pin', 'engine: vivianite, offline: true, version: v9.9.9', [ran], 'viv', {}, ran)
      await run('viv-pin-kept', `engine: auto, version: 9.9.9, mirror: 'http://${H}:${base + 3}'`, [ran], 'viv', {}, ran)
      const bin = `${dir}/bin`; fs.mkdirSync(bin); fs.writeFileSync(`${bin}/viv`, vivianite, { mode: 0o755 })
      await run('viv-path', 'engine: auto, binaryPath: viv', [ran], 'viv-none', { PATH: `${bin}:/usr/bin:/bin` }, ran)
      fs.writeFileSync(`${bin}/bad`, '#!/bin/sh\necho "ERROR no luck"\nexit 1\n', { mode: 0o755 })
      need('a program that never starts ends the proxy', await run('viv-bad', `engine: auto, binaryPath: '${bin}/bad'`, ['error starting via: vivianite did not start: it ended with code 1: no luck']) === 1)
      need('another version is not there', await run('viv-other', 'engine: vivianite, offline: true, version: 1.0.0', ['vivianite 1.0.0 is neither installed']) === 1)
      need('nothing to run', await run('viv-none', 'engine: auto, offline: true', ['via.offline is set'], 'viv-none') === 1)
    })()
  ])
  console.log('PASS download'); process.exit(0)
})()
