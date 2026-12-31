// node player_real.js LOBBY_BINARY BASEPORT [VERSION...] : apps/lobby in front of real Paper servers that insist on a resource pack
const mineflayer = require('mineflayer'); const mc = require('minecraft-protocol'); const fs = require('fs'); const { spawn } = require('child_process')
const [bin, base] = [process.argv[2], +process.argv[3]]; const versions = process.argv.length > 4 ? process.argv.slice(4) : ['1.8.8', '1.16.5', '1.20.4', '1.21.4', '26.1.2']
const HASH = '0123456789abcdef0123456789abcdef01234567'; const sleep = ms => new Promise(r => setTimeout(r, ms))
async function one (version, base) {
  const botv = { '26.1.2': '26.1' }[version] ?? version; const run = i => `${__dirname}/../paper/run/${version}-legacy-${i}`; const log = []; let out = ''
  for (const i of [1, 2]) { fs.mkdirSync(run(i), { recursive: true }); fs.writeFileSync(run(i) + '/ops.json', JSON.stringify([{ uuid: 'f3d28cb0-7225-3cb1-baeb-2dadd2be89ae', name: 'Tester', level: 4 }])) }
  const papers = spawn(`${__dirname}/paper.sh`, [version, base, 'legacy'], { detached: true, env: { ...process.env, PAPER_EXTRA: `resource-pack=http://127.0.0.1:9/srv.zip\nresource-pack-sha1=${HASH}\nresource-pack-hash=${HASH}\nrequire-resource-pack=true` } })
  const proc = spawn(bin, [String(base)]); proc.stderr.on('data', d => { out += d })
  const until = async (what, f, ms = 15000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) throw new Error('timeout: ' + what); await sleep(25) } log.push('ok ' + what) }
  const con = i => { try { return fs.readFileSync(run(i) + '/console.log', 'utf8') } catch { return '' } }
  let bot
  try {
    for (const p of [1, 2]) { let up = false; for (let i = 0; i < 250 && !up; i++) { try { await mc.ping({ host: '127.0.0.1', port: base + p, version: botv, closeTimeout: 1000 }); up = true } catch { await sleep(300) } } if (!up) throw new Error('server not up') }
    bot = mineflayer.createBot({ host: '127.0.0.1', port: base, version: botv, username: 'Tester', auth: 'offline', viewDistance: 'tiny' })
    const c = bot._client; const packs = [], transfers = [], jar = {}, lines = []; let logins = 0, ended = null
    bot.on('error', e => { ended = e.stack }); bot.on('kicked', r => { ended = JSON.stringify(r) }); bot.on('end', r => { ended = ended || r }); bot.on('messagestr', m => lines.push(m)); bot.on('actionBar', m => lines.push('bar ' + m))
    const modern = mc.states && require('minecraft-data')(botv).isNewerOrEqualTo('1.20.3')
    const take = d => { packs.push([d.url, c.state]); for (const r of modern ? [3, 4, 0] : [3, 0]) c.write('resource_pack_receive', { uuid: d.uuid, hash: d.hash, result: r }) }
    c.on('resource_pack_send', take); c.on('add_resource_pack', take); c.on('login', () => logins++); c.on('transfer', d => transfers.push(`${d.host}:${d.port}`))
    c.on('store_cookie', d => { jar[d.key] = d.value }); c.on('cookie_request', d => c.write('cookie_response', { key: d.cookie, value: jar[d.cookie] }))
    const v = x => require('minecraft-data')(botv).isNewerOrEqualTo(x); const bars = [], sounds = []; let news = 0
    c.on('boss_bar', d => bars.push(JSON.stringify(d))); c.on('entity_sound_effect', d => sounds.push(d.entityId)); c.on('player_info', d => { if (JSON.stringify(d).includes('New: /pack')) news++ })
    // What the lobby shows on each server
    const shown = async (server, n) => until('extras on ' + server, () => news === n && (!v('1.9') || bars.some(b => b.includes(server))) && (!v('1.19.3') || (sounds.length === n && sounds.at(-1) === bot.entity.id)))
    await until('join', () => logins === 1); await shown('lobby', 1); await sleep(1500)
    if (packs.length !== 1 || !packs[0][0].endsWith('srv.zip')) throw new Error('packs ' + JSON.stringify(packs))
    log.push(`pack in ${packs[0][1]}`)
    bot.chat('/server game'); await until('switch', () => logins === 2 && /Tester.*logged in with entity id/.test(con(2))); await shown('game', 2); await sleep(1500)
    if (packs.length !== 1) throw new Error('pack shown again ' + JSON.stringify(packs))
    bot.chat('/pack http://127.0.0.1:9/own.zip'); await until('own pack', () => packs.length === 2)
    bot.chat('still here'); await until('chat', () => lines.some(l => l.includes('still here')))
    if (jar && require('minecraft-data')(botv).isNewerOrEqualTo('1.20.5')) {
      bot.chat('/transfer other.example 1234'); await until('transfer by Paper', () => transfers.includes('other.example:1234'))
      bot.chat('/visit third.example 99'); await until('transfer by the proxy', () => transfers.includes('third.example:99'))
      bot.chat('/note real'); await until('cookie kept', () => jar['lobby:note']); bot.chat('/note'); await until('cookie back', () => lines.some(l => l.includes('Your note: real')))
    }
    await sleep(500); if (ended) throw new Error('ended ' + ended)
    console.log(`PASS real player ${version}: ${log.join(', ')}`); return true
  } catch (e) { console.log(`FAIL real player ${version}: ${e.message}\n   ${log.join(', ')}\n   ${out.trim().split('\n').slice(-5).join('\n   ')}\n   ${con(1).trim().split('\n').slice(-5).join('\n   ')}`); return false } finally { try { process.kill(-papers.pid, 'SIGKILL') } catch {} proc.kill('SIGKILL'); bot?.end() }
}
(async () => { const r = await Promise.all(versions.map((v, i) => one(v, base + 500 + i * 10))); console.log(`${r.filter(Boolean).length} of ${r.length}`); process.exit(r.every(Boolean) ? 0 : 1) })()
