import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
const binary = process.env.XHSKY_BIN ?? fileURLToPath(new URL('../bin/xh-sky-e2e', import.meta.url))
import {
  expect,
  type Page,
  type APIRequestContext,
} from '../web/node_modules/@playwright/test/index.mjs'

// These relations are projected by meta.PublicationTables. Live settings need no reload.
const configurationTables = new Set([
  'sys_subsystem',
  'sys_tablecategory',
  'sys_table',
  'sys_column',
  'sys_tablesql',
  'ad_aliastable',
  'sys_refbytable',
  'sys_limitvalue_group',
  'sys_limitvalue',
  'sys_directory',
  'sys_accordion',
  'sys_action',
  'sys_syscommand',
  'ad_v_column',
  'b_display_binding',
  'sys_listdataconf',
  'sys_listuiconf',
  'sys_objuiconf',
  'sys_portal',
  're_print_template',
  'sys_option',
  // Plan H configuration tables (option groups 1056; the dashboards of 1058 and
  // kanban layouts of 1059 were removed by 1063).
  'sys_option_group',
  'sys_sequence',
  'sys_process',
  'sys_process_para',
  'sys_trigger',
  'sys_processqueue',
  'au_process',
  'au_phase',
  'au_phase_user',
  'au_process_tpl',
  'au_definition_revision',
  're_report',
  're_v_cxtab',
  're_v_cxtab_category',
  're_cxtab_dimension',
  're_cxtab_fact',
  're_cxtab_jpara',
  're_cxtab_reftable',
  're_cxtab_dexp',
  're_cxtab_sql',
  're_query',
  'xhsky_lookup',
  'bc_report_file',
  'bc_ba_template_file',
])

/** Existing fixture changes require the same explicit reload as administrator edits. */
export async function publishMetadata(page: Page | APIRequestContext) {
  const client = 'request' in page ? page.request : page
  const me = await (await client.get('/api/me')).json()
  const response = await client.post('/api/b/commands/RELOAD_SCHEMA', {
    data: { confirmed: true },
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
}

/** Restore fixtures before publishing once; never leave deleted fixtures in runtime views. */
export async function restoreMetadata(
  page: Page | APIRequestContext,
  restore: () => unknown | Promise<unknown>,
) {
  // A failed restore must not publish a partially restored configuration.
  await restore()
  await publishMetadata(page)
  const client = 'request' in page ? page.request : page
  const response = await client.get('/api/b/commands/RELOAD_SCHEMA')
  expect(response.ok(), await response.text()).toBeTruthy()
  expect((await response.json()).count, 'fixture cleanup left unpublished metadata').toBe(0)
}

export async function publishConfigurationChange(
  page: Page | APIRequestContext,
  path: string,
  method: string,
) {
  if (method === 'GET') return
  const table = /^\/data\/([^/?]+)/.exec(path)?.[1] ?? ''
  if (
    configurationTables.has(table.toLowerCase()) ||
    /^\/views\//.test(path) ||
    (/^\/e\/(?:config|queries)\//.test(path) && !/\/(?:run|export|plan)$/.test(path)) ||
    /^\/bc\/(?:reports|cxtabs|templates)\/\d+\/(?:file|sync)$/.test(path) ||
    /^\/b\/(?:layouts|publish)/.test(path)
  )
    await publishMetadata(page)
}

export function e2eSQL(statement: string) {
  const url = new URL(process.env.E2E_DATABASE_URL!)
  if (
    !/^\/xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(url.pathname) ||
    decodeURIComponent(url.username) !== 'xhsky_owner'
  )
    throw new Error('Isolated xhsky_e2e* database required')
  const result = execFileSync('psql', ['-X', '-qAt', '-v', 'ON_ERROR_STOP=1', '-c', statement], {
    env: {
      ...process.env,
      PGDATABASE: url.pathname.slice(1),
      PGHOST: url.hostname,
      PGPORT: url.port || '5432',
      PGUSER: 'xhsky_owner',
      PGPASSWORD: decodeURIComponent(url.password),
    },
    encoding: 'utf8',
  }).trim()
  publishSQLConfiguration(statement)
  return result
}

/** SQL fixtures use the same publisher through the local CLI; never alter projections. */
export function publishSQLConfiguration(statement: string) {
  const targets = statement.matchAll(
    /\b(?:update|insert\s+into|delete\s+from)\s+(?:public\.)?([a-z_][a-z_0-9]*)(?![a-z_0-9.])/gi,
  )
  if (![...targets].some(([, table]) => configurationTables.has(table!.toLowerCase()))) return
  const parsed = new URL(process.env.E2E_DATABASE_URL!)
  if (!/^\/xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(parsed.pathname))
    throw new Error('isolated E2E database required')
  execFileSync(binary, ['publish'], {
    env: { ...process.env, DATABASE_URL: process.env.E2E_DATABASE_URL! },
    stdio: 'pipe',
  })
}
