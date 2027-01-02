// node player.js LOBBY_BINARY BASEPORT [VERSION...] : apps/lobby with two scripted servers and a client on many versions
const mc = require('minecraft-protocol'); const nbt = require('prismarine-nbt'); const { spawn } = require('child_process')
const [bin, base] = [process.argv[2], +process.argv[3]]
const ALL = ['1.7', '1.8.8', '1.12.2', '1.16.5', '1.17.1', '1.19.4', '1.20.2', '1.20.4', '1.20.6', '1.21.4', '1.21.11', '26.1']
const versions = process.argv.length > 4 ? process.argv.slice(4) : ALL
const HASH = '0123456789abcdef0123456789abcdef01234567'
const sleep = ms => new Promise(r => setTimeout(r, ms))
async function one (version, base) {
  const data = require('minecraft-data')(version); const v = x => data.isNewerOrEqualTo(x)
  let out = ''; const log = []
  const proc = spawn(bin, [String(base)]); proc.stderr.on('data', d => { out += d })
  const until = async (what, f, ms = 6000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) throw new Error('timeout: ' + what); await sleep(15) } log.push('ok ' + what) }
  const never = async (what, f) => { await sleep(150); if (f()) throw new Error('unexpected: ' + what) }
  const servers = {}
  const server = (name, port, id) => {
    const s = servers[name] = mc.createServer({ 'online-mode': false, port, host: '127.0.0.1', version, registryCodec: data.registryCodec || data.loginPacket?.dimensionCodec, hideErrors: true })
    s.got = []; s.brands = []; s.locale = null
    s.on('login', c => { c.on('packet', (d, m) => { s.got.push([m.name, d]); if (m.name === 'custom_payload' && /brand/i.test(d.channel)) s.brands.push(d.data.toString()) }) })
    s.on('playerJoin', c => {
      s.last = c; c.on('error', () => {})
      c.write('login', { gameMode: 0, dimension: 0, difficulty: 1, levelType: 'default', ...data.loginPacket, enforceSecureChat: false, entityId: id, hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10, reducedDebugInfo: false, enableRespawnScreen: true, isDebug: false, isFlat: false })
    })
    s.answers = () => s.got.filter(([n]) => n === 'resource_pack_receive').map(([, d]) => d.result)
    return s
  }
  const lobby = server('lobby', base + 1, 1), game = server('game', base + 2, 2)
  const chan = v('1.13') ? 'minecraft:brand' : 'MC|Brand'; const text = s => Buffer.concat(v('1.8') ? [Buffer.from([s.length]), Buffer.from(s)] : [Buffer.from(s)])
  const comp = s => v('1.20.3') ? nbt.comp({ text: nbt.string(s) }) : JSON.stringify({ text: s })
  let c
  try {
    await until('listening', () => out.includes('listening'))
    c = mc.createClient({ host: '127.0.0.1', port: base, version, username: 'Tester', auth: 'offline', brand: 'mybrand' })
    let told = false; c.on('state', st => { if (st === 'configuration' && !told) { told = true; setImmediate(() => c.write('custom_payload', { channel: chan, data: text('mybrand') })) } })
    const got = []; let ended = null; c.on('packet', (d, m) => got.push([m.name, d])); c.on('error', e => { ended = e.stack }); c.on('end', r => { ended = ended || r })
    const seen = (...names) => got.filter(([n]) => names.includes(n)).map(([, d]) => d)
    const has = (s, ...names) => seen(...names).some(d => JSON.stringify(d).includes(s))
    const TITLES = ['title', 'set_title_text', 'set_title_subtitle'], BAR = v('1.17') ? ['action_bar'] : v('1.11') ? ['title'] : ['chat'], CHAT = ['chat', 'system_chat'], PACK = ['resource_pack_send', 'add_resource_pack']
    await until('join lobby', () => seen('login').length === 1)
    if (v('1.8')) {
      await until('title', () => has('Welcome', ...TITLES) && has('Tester', ...TITLES))
      await until('tab list', () => has('You are on', 'playerlist_header') && has('lobby', 'playerlist_header'))
    }
    // brands, both ways
    if (!v('1.20.2')) c.write('custom_payload', { channel: chan, data: text('mybrand') })
    await until('client brand', () => lobby.brands.some(b => b.includes('mybrand')))
    if (!v('1.20.2') && !lobby.brands.some(b => b.endsWith('mybrand (Gate by Minekube)'))) throw new Error('brand ' + lobby.brands)
    lobby.last.write('custom_payload', { channel: chan, data: text('srv') })
    await until('server brand', () => seen('custom_payload').some(d => /brand/i.test(d.channel) && Buffer.from(d.data).toString().endsWith('srv (Gate by Minekube)')))
    if (v('1.8')) {
      const answer = (d, r) => c.write('resource_pack_receive', { uuid: d.uuid, hash: d.hash, result: r })
      // the proxy's own pack: no server hears of it
      c.chat('/pack http://127.0.0.1/own.zip')
      await until('own pack', () => seen(...PACK).length === 1 && has('own.zip', ...PACK))
      const own = seen(...PACK)[0]; answer(own, 3); answer(own, 0)
      await until('pack status', () => has('Loaded', ...BAR))
      await never('answer for the own pack', () => lobby.answers().length)
      // the server's pack
      const id = '11111111-2222-3333-4444-555555555555'
      const send = (s, hash, url = 'http://127.0.0.1/srv.zip', uuid = id, forced = false) => s.last.write(v('1.20.3') ? 'add_resource_pack' : 'resource_pack_send', { uuid, url, hash, forced })
      send(lobby, HASH); await until('server pack', () => seen(...PACK).length === 2)
      const theirs = seen(...PACK)[1]; answer(theirs, 3); if (v('1.20.3')) answer(theirs, 4); answer(theirs, 0)
      const full = v('1.20.3') ? '3,4,0' : '3,0'
      await until('answers', () => lobby.answers().join() === full)
      send(lobby, HASH); await until('known pack answered', () => lobby.answers().join() === full + ',' + full)
      if (seen(...PACK).length !== 2) throw new Error('known pack shown')
      // a no counts for later packs, up to 1.20.2
      send(lobby, '', 'http://127.0.0.1/no.zip'); await until('third pack', () => seen(...PACK).length === 3); answer(seen(...PACK)[2], 1)
      await until('refused', () => lobby.answers().at(-1) === 1)
      const n = lobby.answers().length; send(lobby, '', 'http://127.0.0.1/again.zip', '11111111-2222-3333-4444-555555555556')
      if (v('1.20.3')) await until('fourth pack', () => seen(...PACK).length === 4)
      else { await until('refused at once', () => lobby.answers().length === n + 1 && lobby.answers().at(-1) === 1); if (seen(...PACK).length !== 3) throw new Error('shown after no') }
      if (v('1.17') && !v('1.20.3')) { // but a required one may ask again
        send(lobby, '', 'http://127.0.0.1/must.zip', id, true); await until('required pack', () => has('must.zip', ...PACK)); answer({}, 3); answer({}, 0)
        await until('accepted after all', () => lobby.answers().slice(-2).join() === '3,0')
      }
    }
    if (v('1.19')) {
      lobby.last.write('server_data', { motd: comp('theirs'), description: comp('theirs'), icon: undefined, iconBytes: undefined, enforcesSecureChat: true, previewsChat: false })
      await until('server data', () => has('The Lobby', 'server_data')); const d = seen('server_data').find(d => JSON.stringify(d).includes('The Lobby'))
      if (JSON.stringify(d).includes('theirs') || !(d.iconBytes || d.icon) || (!v('1.20.5') && d.enforcesSecureChat !== true)) throw new Error('server data ' + JSON.stringify(d).slice(0, 300))
    }
    const before = seen('playerlist_header').length, packs = seen(...PACK).length
    c.chat('/server game'); await until('join game', () => seen('login').length === 2 && game.last); await sleep(100)
    if (v('1.8')) {
      await until('new tab list', () => seen('playerlist_header').slice(before).some(d => JSON.stringify(d).includes('game')))
      if (!v('1.20.3')) { // still there after the switch, but 1.20.2 forgets it and is asked again
        if (v('1.20.2')) { await until('pack again', () => seen(...PACK).length === packs + 1); const p = seen(...PACK).at(-1); if (!p.url.includes('must.zip')) throw new Error('again ' + p.url) }
      }
    }
    if (v('1.20.2')) { if (!game.brands.some(b => b.endsWith('mybrand'))) throw new Error('second server got brands ' + game.brands) }
    if (v('1.20.5')) {
      const jar = {}; c.on('store_cookie', d => { jar[d.key] = d.value }); c.on('cookie_request', d => c.write('cookie_response', { key: d.cookie, value: jar[d.cookie] }))
      c.chat('/note hi there'); await until('stored', () => jar['lobby:note']?.toString() === 'hi there')
      c.chat('/note'); await until('cookie hook', () => has('Your note: hi there', ...CHAT))
      await never('cookie at the server', () => game.got.some(([n]) => n === 'cookie_response'))
      game.last.write('store_cookie', { key: 'srv:x', value: Buffer.from('abc') }); await until('server cookie', () => jar['srv:x']?.toString() === 'abc')
      game.last.write('cookie_request', { cookie: 'srv:x' })
      await until('server got cookie', () => game.got.some(([n, d]) => n === 'cookie_response' && d.key === 'srv:x' && d.value?.toString() === 'abc'))
      game.last.write('transfer', { host: 'other.example', port: 1234 }); await until('server transfer', () => seen('transfer').some(d => d.host === 'other.example' && d.port === 1234))
      c.chat('/visit third.example 4321'); await until('own transfer', () => seen('transfer').some(d => d.host === 'third.example' && d.port === 4321))
    }
    c.chat('/hub'); await until('back in the lobby', () => seen('login').length === 3)
    await sleep(100); if (ended) throw new Error('ended ' + ended)
    console.log(`PASS player ${version} (${log.length} steps)`); return true
  } catch (e) {
    console.log(`FAIL player ${version}: ${e.message}\n   ${log.join(', ')}\n   ${out.trim().split('\n').slice(-6).join('\n   ')}`); return false
  } finally { proc.kill('SIGKILL'); c?.end(); for (const s of Object.values(servers)) s.close() }
}
(async () => {
  const r = await Promise.all(versions.map((v, i) => one(v, base + i * 5)))
  console.log(`${r.filter(Boolean).length} of ${r.length}`); process.exit(r.every(Boolean) ? 0 : 1)
})()
