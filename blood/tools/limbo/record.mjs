// node record.mjs HOST PORT VERSION OUT_DIR : saves the registries and tags that Mojang's own server
// sends to a client without data packs. gen.mjs turns them into pkg/limbo/data.blood.
import { createRequire } from 'node:module'
import fs from 'node:fs'
const mc = createRequire(import.meta.resolve('../../tests/e2e/'))('minecraft-protocol')
const [host, port, version, out] = process.argv.slice(2)
const c = mc.createClient({ host, port: +port, version, username: 'Recorder', auth: 'offline' })
const found = { registries: [] }
c.on('packet', (d, m, _, raw) => {
  const hex = Buffer.from(raw).toString('hex')
  if (m.state === 'configuration' && m.name === 'registry_data') found.registries.push({ id: d.id, entries: d.entries.map(e => e.key), raw: hex })
  if (m.state === 'configuration' && m.name === 'tags') found.tags = hex
  if (m.state === 'configuration' && m.name === 'feature_flags') found.features = hex
  if (m.state === 'play') {
    fs.writeFileSync(`${out}/recorded.json`, JSON.stringify(found))
    console.log(`${found.registries.length} registries`)
    process.exit(0)
  }
})
c.on('error', e => { console.error(e.message); process.exit(1) })
