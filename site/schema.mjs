import assert from 'node:assert/strict'
import Ajv from 'ajv'
import addFormats from 'ajv-formats'
import { read } from './content.mjs'

const config = JSON.parse(read('context7.json'))
const url = 'https://context7.com/schema/context7.json'
assert.equal(config.$schema, url)
const response = await fetch(url, { signal: AbortSignal.timeout(30000), redirect: 'error' })
if (!response.ok) throw new Error('Context7 schema returned HTTP ' + response.status)
const schema = await response.json()
assert.equal(schema.$id, url)
const validate = addFormats(new Ajv({ strict: false })).compile(schema)
if (!validate(config)) throw new Error(JSON.stringify(validate.errors))
console.log('Validated context7.json against', url)
