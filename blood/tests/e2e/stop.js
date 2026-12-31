// node stop.js GATE PORT : options, secrets from the environment, and a clean end on SIGTERM and SIGINT
const mc = require('minecraft-protocol'); const fs = require('fs'); const { spawn, spawnSync } = require('child_process'); const end = require('./end')
const [gate, base] = [process.argv[2], +process.argv[3]]; const dir = `${__dirname}/run/stop`; fs.mkdirSync(dir, { recursive: true })
const version = '1.21.4', data = require('minecraft-data')(version), procs = []
const fail = m => { console.log('FAIL stop: ' + m); for (const p of procs) p.kill('SIGKILL'); process.exit(1) }
const until = async (what, f, ms = 8000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) fail('timeout: ' + what); await new Promise(r => setTimeout(r, 20)) } }
setTimeout(() => fail('timeout'), 40000)
const conf = (name, text) => { fs.writeFileSync(`${dir}/${name}.yml`, text); return `${dir}/${name}.yml` }
const run = (args, env = {}) => { const p = spawn(gate, args, { windowsHide: true, env: { ...process.env, ...env } }); p.out = ''; p.stderr.on('data', d => { p.out += d }); p.on('exit', (c, s) => { p.code = c ?? s }); procs.push(p); return p }
;(async () => {
  if (!/--config/.test(spawnSync(gate, ['--help']).stdout) || spawnSync(gate, ['--nope']).status !== 1) fail('help or bad option')
  const s = mc.createServer({ 'online-mode': false, port: base + 1, host: '127.0.0.1', version, registryCodec: data.loginPacket?.dimensionCodec, hideErrors: true })
  s.on('playerJoin', c => { c.write('login', { ...data.loginPacket, entityId: 1, enforceSecureChat: false }); c.on('error', () => {}) })
  const text = `config:\n  bind: 127.0.0.1:${base}\n  onlineMode: false\n  servers: {a: 127.0.0.1:${base + 1}}\n  try: [a]\n  shutdownReason: "see you soon"\n  quota: {connections: {enabled: false}, logins: {enabled: false}}\n`
  for (const [signal, args, env] of [['SIGTERM', ['-c', conf('a', text)], {}], ['SIGINT', [], { GATE_CONFIG: conf('a', text), GATE_DEBUG: 'true' }]]) {
    const p = run(args, env); await until('listening', () => /listening/.test(p.out))
    const c = mc.createClient({ host: '127.0.0.1', port: base, version, username: 'Tester', auth: 'offline', hideErrors: true }); let joined, kick, ended
    c.on('login', () => { joined = 1 }); c.on('kick_disconnect', k => { kick = JSON.stringify(k) }); c.on('end', () => { ended = 1 }); c.on('error', () => {})
    await until('join', () => joined); const t = Date.now(); end(p, signal)
    await until('exit', () => p.code !== undefined); await until('client end', () => ended)
    if (p.code !== 0 || !/shutting down/.test(p.out)) fail(`${signal}: exit ${p.code} ${p.out}`)
    if (!kick?.includes('see you soon')) fail(`${signal}: kicked with ${kick}`)
    console.log(`ok ${signal} after ${Date.now() - t} ms`)
  }
  const secret = conf('b', `config: {bind: '127.0.0.1:${base}', onlineMode: false, forwarding: {mode: velocity}}\n`)
  const bad = run([secret], { GATE_VELOCITY_SECRET: '' }); await until('refusal', () => bad.code !== undefined); if (bad.code !== 1 || !/secret/.test(bad.out)) fail('no secret: ' + bad.out)
  const good = run([secret], { GATE_VELOCITY_SECRET: 'x' }); await until('secret', () => /listening/.test(good.out)); end(good)
  await until('end', () => good.code === 0); console.log('PASS stop'); process.exit(0)
})()
