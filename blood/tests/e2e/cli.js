// node cli.js GATE PORT : command line, config files and environment, as Gate has them. Needs about 5 s
const { spawn, spawnSync } = require('child_process'); const fs = require('fs'); const os = require('os'); const path = require('path'); const mc = require('minecraft-protocol')
const gate = path.resolve(process.argv[2]), base = +process.argv[3], root = path.resolve(__dirname, '../..')
const top = fs.mkdtempSync(path.join(os.tmpdir(), 'gate-cli-')), procs = []; let checks = 0
const end = (m, c) => { console.log(m); procs.forEach(p => p.kill('SIGKILL')); fs.rmSync(top, { recursive: true, force: true, maxRetries: 10 }); process.exit(c) }
const fail = m => end('FAIL cli: ' + m, 1); process.on('uncaughtException', e => fail(e.stack))
const ok = (what, yes, more = '') => { checks++; if (!yes) fail(`${what} ${JSON.stringify(more)}`) }
const env = more => ({ PATH: process.env.PATH, HOME: top, ...more })
const folder = files => { const d = fs.mkdtempSync(top + '/'); for (const [n, t] of Object.entries(files)) fs.writeFileSync(`${d}/${n}`, t); return d }
const run = (args, cwd = top, more = {}) => { const r = spawnSync(gate, args, { cwd, env: env(more), encoding: 'utf8', timeout: 5000 }); return { code: r.status, out: r.stdout, err: r.stderr, all: r.stdout + r.stderr } }
const quota = 'quota: {connections: {enabled: false}, logins: {enabled: false}}'
const conf = (port, more = '') => `config: {bind: '127.0.0.1:${port}', ${quota}${more}}\n`

// Runs the proxy until it listens, answers a ping and has written `line`, and returns what it wrote.
async function serves (what, port, args, cwd, more, line = /listening on/) {
  const p = spawn(gate, args, { cwd, env: env(more) }); procs.push(p); let log = ''; p.stderr.on('data', d => { log += d }); p.stdout.on('data', d => { log += d })
  const t = Date.now(); while (!/listening on/.test(log)) { if (p.exitCode !== null || Date.now() - t > 6000) fail(`${what}: no start ${log}`); await new Promise(r => setTimeout(r, 10)) }
  const pong = await mc.ping({ host: '127.0.0.1', port, version: '1.21.4', noPongTimeout: 50 }); checks++
  while (!line.test(log)) { if (p.exitCode !== null || Date.now() - t > 6000) fail(`${what}: no ${line} in ${log}`); await new Promise(r => setTimeout(r, 10)) }
  p.kill('SIGKILL'); return { log, pong }
}

function options () {
  for (const [args, more] of [[['--nope']], [['-c']], [['-v', 'x']], [['config', '-t', 'x']], [['config', '--nope']], [[], { GATE_DEBUG: 'maybe' }], [[], { GATE_VERBOSITY: 'x' }]]) { const r = run(args, top, more); ok('bad option ' + args, r.code === 1, r) }
  const nope = run(['--nope']); ok('usage text', /^Incorrect Usage: /.test(nope.out) && /--config/.test(nope.out) && /nope/.test(nope.err), nope)
  for (const a of ['-h', '--help']) { const r = run([a]); ok('help', r.code === 0 && ['--config', '--debug', '--verbosity', '--init-config', '--no-auto-reload', '--version'].every(o => r.out.includes(o)), r) }
  for (const a of ['-V', '--version']) { const r = run([a]); ok('version', r.code === 0 && /^gate version \d+\.\d+\.\d+\n$/.test(r.out), r) }
}

function templates () {
  const files = { full: 'config.yml', ...Object.fromEntries(['minimal', 'simple', 'lite', 'bedrock'].map(t => [t, `apps/gate/templates/${t}.yml`])) }
  for (const [t, f] of Object.entries(files)) { const r = run(['config', '--type', t]); ok('template ' + t, r.code === 0 && r.out === fs.readFileSync(`${root}/${f}`, 'utf8'), r.err) }
  ok('default template', run(['config']).out === run(['config', '-t', 'full']).out)
  const d = folder({}), file = `${d}/config.yml`
  ok('write', run(['config', '-t', 'simple', '--write'], d).code === 0 && fs.readFileSync(file, 'utf8') === run(['config', '-t', 'simple']).out)
  ok('write twice', run(['config', '--write'], d).code === 1 && fs.readFileSync(file, 'utf8') === run(['config', '-t', 'simple']).out)
  ok('force', run(['config', '--write', '--force'], d).code === 0 && fs.readFileSync(file, 'utf8') === run(['config']).out)
}

function refusals () {
  const d = folder({ 'bad.yml': 'config: {', 'dup.yml': 'config:\n  bind: a:1\n  bind: b:1\n', 'x.toml': 'a = 1\n', 'bad.json': '{,}', 'type.yml': 'config: {status: 5}\n', 'check.yml': conf(1, ', try: [b], compression: {level: 77}'), 'secret.yml': conf(1, ', forwarding: {mode: velocity}') })
  for (const f of ['none.yml', 'bad.yml', 'dup.yml', 'x.toml', 'bad.json', 'type.yml']) { const r = run(['-c', f], d); ok('unreadable ' + f, r.code === 2 && r.all.includes(f), r) }
  ok('GATE_CONFIG must exist', run([], d, { GATE_CONFIG: 'none.yml' }).code === 2)
  const r = run(['-c', 'check.yml'], d); ok('validation', r.code === 1 && /config validation errors \(errors: 2, warns: 1\)/.test(r.err) && /Fallback\/try server/.test(r.err) && /compression level 77/.test(r.err) && /No backend servers/.test(r.err), r)
  ok('missing secret', run(['-c', 'secret.yml'], d).code === 1)
  ok('TOML is found but not read', run([], folder({ 'config.toml': 'a = 1\n', 'config.yml': conf(1) })).code === 2)
}

async function starts () {
  const json = JSON.stringify({ config: { bind: `127.0.0.1:${base}`, onlineMode: false, status: { motd: { text: 'from json' }, showMaxPlayers: 5 } } })
  const init = `${folder({})}/new.yml`
  const all = [
    serves('named', base + 1, ['-c', 'my.yaml'], folder({ 'my.yaml': conf(base + 1), 'config.yml': conf(1) })),
    serves('found', base + 2, [], folder({ 'config.yml': conf(base + 2) })),
    serves('GATE_CONFIG', base + 3, [], folder({ 'other.yml': conf(base + 3) }), { GATE_CONFIG: 'other.yml' }),
    serves('option before variable', base + 4, ['--config=a.yml'], folder({ 'a.yml': conf(base + 4) }), { GATE_CONFIG: 'none.yml' }),
    serves('localhost and Go values', base + 5, [], folder({ 'config.yml': `config:\n  bind: localhost:${base + 5}\n  onlineMode: off\n  readTimeout: 1m30.5s\n  status: {showMaxPlayers: 1_000}\n` })),
    serves('secret', base + 6, [], folder({ 'config.yml': conf(base + 6, ', forwarding: {mode: velocity}') }), { GATE_VELOCITY_SECRET: 'x' }),
    serves('viper secret', base + 7, [], folder({ 'config.yml': conf(base + 7, ', forwarding: {mode: bungeeguard}') }), { GATE_BUNGEEGUARDSECRET: 'x' }),
    serves('json before yml', base, [], folder({ 'config.json': json, 'config.yml': conf(1) })).then(({ pong }) => ok('json status', pong.players.max === 5 && JSON.stringify(pong.description).includes('from json'), pong)),
    serves('debug', base + 8, ['-d'], folder({ 'config.yml': conf(base + 8) }), {}, /DEBUG/)
  ]
  await Promise.all(all)
  // The full config listens on the default port, which may be taken, so only the file counts.
  const p = spawn(gate, ['-c', init, '--init-config'], { env: env() }); procs.push(p)
  const t = Date.now(); while (!fs.existsSync(init) || !fs.statSync(init).size) { if (Date.now() - t > 5000) fail('--init-config wrote nothing'); await new Promise(r => setTimeout(r, 10)) }
  p.kill('SIGKILL'); ok('--init-config', /^config:/m.test(fs.readFileSync(init, 'utf8')))
  const own = folder({ 'config.yml': conf(base + 9) }); await serves('GATE_INIT_CONFIG', base + 9, [], own, { GATE_INIT_CONFIG: 'true' })
  ok('--init-config keeps a file', fs.readFileSync(`${own}/config.yml`, 'utf8') === conf(base + 9))
}

options(); templates(); refusals(); starts().then(() => end(`PASS cli ${checks} checks`, 0))
