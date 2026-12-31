// node player_gate.js GATE_BINARY BASEPORT : reserved names, icon files, ping logs and chat order with the stock proxy, and Gate's own config.yml
const mc = require('minecraft-protocol'); const zlib = require('zlib'); const fs = require('fs'); const { spawn } = require('child_process')
const [gate, base] = [process.argv[2], +process.argv[3]]; const dir = `${__dirname}/run/player-gate`; fs.mkdirSync(dir, { recursive: true })
const sleep = ms => new Promise(r => setTimeout(r, ms)); const procs = []; const outs = {}
const fail = m => { console.log(`FAIL player gate: ${m}\n   ${Object.values(outs).join('\n').trim().split('\n').slice(-8).join('\n   ')}`); procs.forEach(p => p.kill('SIGKILL')); process.exit(1) }
const until = async (what, f, ms = 6000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) fail('timeout: ' + what); await sleep(15) } }
const start = async (name, text, args = {}) => { fs.writeFileSync(`${dir}/${name}.yml`, text); outs[name] = ''; const p = spawn(gate, [`${dir}/${name}.yml`]); procs.push(p); p.stderr.on('data', d => { outs[name] += d }); await until(name + ' listens', () => /listening|cannot/.test(outs[name])); return p }
const join = (version, username, port) => new Promise(res => { const c = mc.createClient({ host: '127.0.0.1', port, version, username, auth: 'offline' }); let r = null; c.on('error', () => {}); c.on('login', () => res({ c })); for (const e of ['disconnect', 'kick_disconnect']) c.on(e, d => { r = JSON.stringify(d); c.why = r; res({ c, why: r }) }); c.on('end', () => { c.gone = true; res({ c, why: r }) }) })
;(async () => {
  const chunk = (name, data) => { const b = Buffer.concat([Buffer.alloc(4), Buffer.from(name), data, Buffer.alloc(4)]); b.writeUInt32BE(data.length); b.writeUInt32BE(zlib.crc32(b.subarray(4, -4)), b.length - 4); return b }
  const icon = Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 13, 10, 26, 10]), chunk('IHDR', Buffer.from([0, 0, 0, 64, 0, 0, 0, 64, 8, 6, 0, 0, 0])), chunk('IDAT', zlib.deflateSync(Buffer.alloc(64 * 257))), chunk('IEND', Buffer.alloc(0))]); fs.writeFileSync(`${dir}/icon.png`, icon)
  await start('own', `config:
  bind: 127.0.0.1:${base}
  onlineMode: false
  forceKeyAuthentication: false
  quota: {connections: {enabled: false}, logins: {enabled: false}}
  servers: {a: 127.0.0.1:${base + 1}, b: 127.0.0.1:${base + 2}}
  try: [a, b]
  offlineModeUsernameBlacklist: [Notch]
  offlineModeUsernameBlacklistReason: Not you
  status: {logPingRequests: true, favicon: ${dir}/icon.png}
`)
  if (/WARN(?!.*offline mode)/.test(outs.own)) fail('warned')
  const st = await mc.ping({ host: '127.0.0.1', port: base, version: '1.20.4' })
  if (st.favicon !== 'data:image/png;base64,' + icon.toString('base64')) fail('icon ' + st.favicon)
  await until('ping log', () => /INFO.*asked for the status of "127.0.0.1" with version 765/.test(outs.own))
  for (const [i, version] of ['1.19.2', '1.20.4'].entries()) {
    const data = require('minecraft-data')(version)
    const s = mc.createServer({ 'online-mode': false, port: base + 1 + i, host: '127.0.0.1', version, registryCodec: data.registryCodec || data.loginPacket?.dimensionCodec, hideErrors: true }); let chats = 0
    s.on('playerJoin', p => { p.on('error', () => {}); for (const n of ['chat_message', 'chat_command']) p.on(n, () => chats++); p.write('login', { ...data.loginPacket, enforceSecureChat: false, entityId: 1, hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10, reducedDebugInfo: false, enableRespawnScreen: true, isDebug: false, isFlat: false }) })
    const r = await join(version, 'nOTCH', base); if (!r.why?.includes('Not you')) fail(`${version} let a reserved name in: ${r.why}`)
    const { c, why } = await join(version, 'Jeb', base); if (why) fail(`${version} refused Jeb: ${why}`)
    await sleep(100); c.chat('one'); c.chat('two'); await until('chat', () => chats === 2)
    const now = Date.now; Date.now = () => now() - 60000; c.chat('late'); Date.now = now
    await until('out of order kick', () => c.gone); if (!c.why?.includes('out_of_order_chat')) fail('kicked with ' + c.why); if (chats !== 2) fail('late chat went on')
    s.close()
  }
  // the stock config, on another port
  const stock = fs.readFileSync(`${__dirname}/../../config.yml`, 'utf8'); const moved = stock.replace(/^  bind: .*$/m, `  bind: 127.0.0.1:${base + 5}`); if (moved === stock) fail('no bind in config.yml')
  await start('stock', moved); if (!/listening/.test(outs.stock) || /WARN|ERROR/.test(outs.stock)) fail('stock config: ' + outs.stock)
  const own = await mc.ping({ host: '127.0.0.1', port: base + 5, version: '1.21.4' }); if (!own.favicon?.startsWith('data:image/png') || own.players.max !== 1000) fail('stock status')
  console.log('PASS player gate'); procs.forEach(p => p.kill('SIGKILL')); process.exit(0)
})().catch(e => fail(e.stack))
