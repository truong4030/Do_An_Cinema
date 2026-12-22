const assert = require('node:assert/strict')
const { test } = require('node:test')
const { randomBytes } = require('node:crypto')
const { once } = require('node:events')
const { Pool } = require('pg')
const express = require('express')
const jwt = require('jsonwebtoken')
const router = require('../dist/routes/analytics-routes').default
const database = require('../dist/config/database').default
const { authenticatedUser } = require('../dist/services/report-access')
const { parseFilters } = require('../dist/services/report-filters')

process.env.JWT_SECRET = randomBytes(32).toString('hex')
const bearer = (userId, expiresIn = 60) =>
    'Bearer ' + jwt.sign({ userId }, process.env.JWT_SECRET, { expiresIn })

test('only valid, unexpired staff identity tokens are accepted for lookup', () => {
    assert.equal(authenticatedUser(bearer('fixture')), 'fixture')
    for (const header of [undefined, 'Bearer invalid', bearer('fixture', -1), bearer('')]) {
        assert.throws(() => authenticatedUser(header), { status: 401 })
    }
})

test('reject invalid filters instead of silently falling back to chain-wide results', () => {
    for (const query of [
        { branch_id: '' },
        { branch_id: ['a', 'b'] },
        { branch_id: 'HQ001' },
        { start_date: '2026-02-29' },
        { start_date: '2026-12-02', end_date: '2026-12-01' },
        { limit: '0' },
        { offset: '-1' },
        { limit: '1001' },
        { booking_type: 'UNKNOWN' },
        { payment_method: 'unknown' },
        { movie_id: 'x' },
        { branch: 'unrecognized' },
        { group_by: 'week' },
    ])
        assert.throws(() => parseFilters(query, 'time'), { status: 400 })
    assert.equal(parseFilters({ start_date: '2028-02-29' }, 'time').start, '2028-02-29')
})

const dsn = process.env.ANALYTICS_TEST_DSN
const hq1 = '00000000-0000-4000-8000-000000000001'
const hq2 = '00000000-0000-4000-8000-000000000002'
const hq3 = '00000000-0000-4000-8000-000000000003'
const movie = '10000000-0000-4000-8000-000000000001'

// One connection, temporary tables only. Take the column types from a migrated
// test DB, never copy real rows or change shared application data.
test(
    'analytics HTTP + PostgreSQL',
    { skip: !dsn && 'set ANALYTICS_TEST_DSN to a migrated test DB' },
    async (t) => {
        const pool = new Pool({ connectionString: dsn, max: 1 })
        t.after(() => pool.end())
        const original = database.getPool
        database.getPool = () => pool
        t.after(() => {
            database.getPool = original
        })
        for (const table of [
            'users',
            'roles',
            'role_permissions',
            'permissions',
            'staff_branch_assignments',
            'cinema_branches',
            'movies',
            'rooms',
            'showtimes',
            'seats',
            'bookings',
            'payments',
            'cinema_booking_branches',
            'tickets',
            'concession_order_items',
            'cinema_concession_inventory',
            'genres',
            'movie_genres',
        ]) {
            await pool.query(`CREATE TEMP TABLE ${table} AS TABLE public.${table} WITH NO DATA`)
        }
        await pool.query(`SET search_path TO pg_temp, public;
        CREATE TEMP VIEW cinema_staff_scope AS SELECT user_id,branch_id FROM pg_temp.staff_branch_assignments;
        ALTER TABLE cinema_branches ADD PRIMARY KEY (id);
        ALTER TABLE rooms ADD PRIMARY KEY (id);
        INSERT INTO roles(id,name) VALUES ('a','admin'), ('m','manager_staff'), ('t','ticket_staff');
        INSERT INTO users(id,role_id,status) VALUES
            ('admin','a','ACTIVE'), ('mgr','m','ACTIVE'), ('staff','t','ACTIVE'), ('disabled','a','INACTIVE');
        INSERT INTO permissions(id,code) VALUES ('rv','report_view');
        INSERT INTO permissions(id,code) SELECT code,code FROM public.cinema_access_rules WHERE section=6 AND code<>'report_view';
        INSERT INTO role_permissions(role_id,permission_id) SELECT r.id,p.id FROM pg_temp.roles r CROSS JOIN pg_temp.permissions p WHERE r.id IN ('m','a');
        INSERT INTO cinema_branches(id,code,name,status) VALUES
            ('${hq1}','HQ001','First','ACTIVE'), ('${hq2}','HQ002','Second','ACTIVE'),
            ('${hq3}','HQ003','Third','DRAFT');
        INSERT INTO staff_branch_assignments(user_id,branch_id) VALUES ('mgr','${hq2}');
        INSERT INTO movies(id,title) VALUES ('${movie}','Movie'),('other','Other');
        INSERT INTO genres(id,name) VALUES ('g','Drama'),('z','Music');
        INSERT INTO movie_genres(movie_id,genre_id) VALUES ('${movie}','g'),('${movie}','z');
        INSERT INTO rooms(id,branch_id,room_number) VALUES ('r1','${hq1}',1),('r2','${hq2}',1);
        INSERT INTO seats(id,room_id,status) VALUES
            ('a','r1','AVAILABLE'),('b','r1','AVAILABLE'),('c','r2','AVAILABLE'),
            ('d','r2','AVAILABLE'),('e','r2','BLOCKED');
        INSERT INTO showtimes(id,room_id,movie_id,start_time,status) VALUES
            ('st1','r1','${movie}','2026-12-20T08:00:00Z','SCHEDULED'),
            ('st2','r2','${movie}','2026-12-20T08:00:00Z','SCHEDULED'),
            ('st3','r2','other','2026-12-21T08:00:00Z','SCHEDULED'),
            ('st4','r2','other','2026-12-20T11:00:00Z','SCHEDULED'),
            ('st5','r2','other','2026-12-20T16:00:00Z','CANCELED');
        INSERT INTO bookings(id,showtime_id,booking_type,status,original_amount,discount_amount,
                             concession_amount,total_amount,voucher_code) VALUES
            ('multi','st1','ONLINE','CONFIRMED',120000,20000,50000,150000,'SAVE20'),
            ('cash','st2','OFFLINE','CONFIRMED',65000,0,27000,92000,null),
            ('expired','st2','ONLINE','CANCELLED',57000,0,0,57000,null),
            ('pending','st2','ONLINE','PENDING',57000,0,0,57000,null),
            ('wrong','st2','OFFLINE','CONFIRMED',80000,0,0,80000,null),
            ('next','st3','OFFLINE','CONFIRMED',60000,0,0,60000,null);
        INSERT INTO cinema_booking_branches(booking_id,branch_id)
            SELECT id, CASE WHEN id='multi' THEN '${hq1}' ELSE '${hq2}' END FROM bookings;
        INSERT INTO payments(booking_id,amount,payment_method,status,payment_date,updated_at) VALUES
            ('multi',150000,'BANK_TRANSFER','COMPLETED','2026-12-13T16:59:00Z','2026-12-13T17:00:00Z'),
            ('cash',92000,'CASH','COMPLETED','2026-12-14T16:59:59.999Z',null),
            ('pending',57000,'','PENDING','2026-12-14T05:10:00Z',null),
            ('expired',57000,'','FAILED','2026-12-14T05:11:00Z',null),
            ('wrong',85000,'CASH','COMPLETED','2026-12-14T05:12:00Z',null),
            ('next',60000,'CASH','COMPLETED','2026-12-14T17:00:00Z',null);
        INSERT INTO tickets(booking_id,showtime_id,seat_id) VALUES
            ('multi','st1','a'), ('multi','st1','b'), ('cash','st2','c'), ('next','st3','d');
        INSERT INTO concession_order_items(booking_id,product_id,name,unit_price,quantity) VALUES
            ('multi','water','Water',10000,2),('multi','pop','Popcorn',30000,1),
            ('cash','coke','Coca-Cola M',27000,1);
        INSERT INTO cinema_concession_inventory(branch_id,id,name,price,stock,active)
            VALUES ('${hq1}','coke','Coca-Cola M',25000,10,true),
                   ('${hq2}','coke','Coca-Cola M',27000,3,true);`)
        const app = express()
        app.use('/api/v1/analytics', router)
        const server = app.listen(0, '127.0.0.1')
        await once(server, 'listening')
        t.after(() => server.close())
        const tokens = new Map()
        const get = async (path, user = 'admin', status = 200) => {
            const base = `http://127.0.0.1:${server.address().port}/api/v1/analytics/`
            if (user && !tokens.has(user)) tokens.set(user, bearer(user))
            const response = await fetch(base + path, {
                headers: user ? { Authorization: tokens.get(user) } : {},
            })
            const result = await response.json()
            assert.equal(response.status, status, path + ' ' + JSON.stringify(result))
            assert.match(response.headers.get('cache-control'), /no-store/)
            return result.data
        }
        const day = 'start_date=2026-12-14&end_date=2026-12-14'
        const report = (kind, filter = '', user = 'admin') =>
            get('revenue/' + kind + '?' + day + filter, user)
        await t.test('valid receipts only, voucher once, no ticket × item fanout', async () => {
            const result = await report('total')
            assert.deepEqual(
                [
                    result.total_revenue,
                    result.total_tickets,
                    result.total_bookings,
                    result.gross_ticket_revenue,
                    result.voucher_discount,
                    result.ticket_revenue,
                    result.concession_revenue,
                    result.voucher_bookings,
                ],
                [242000, 3, 2, 185000, 20000, 165000, 77000, 1],
            )
            assert.equal(result.avg_ticket_price, 55000)
            assert.equal((await report('total', '&branch_id=' + hq2)).total_revenue, 92000)
            assert.equal((await report('total', '&booking_type=ONLINE')).total_revenue, 150000)
            assert.equal((await report('total', '&payment_method=CASH')).total_revenue, 92000)
        })
        await t.test('time boundaries in Vietnam and all groupings', async () => {
            for (const unit of ['day', 'month', 'year']) {
                const rows = await report('time', '&group_by=' + unit)
                assert.equal(rows.length, 1)
                assert.equal(rows[0].total_revenue, 242000)
            }
            assert.equal((await get('revenue/total?start_date=2026-12-15')).total_revenue, 60000)
            assert.equal((await get('revenue/total?end_date=2026-12-13')).total_revenue, 0)
        })
        await t.test(
            'totals reconcile across dimensions, including multi-genre movies',
            async () => {
                for (const kind of [
                    'by-branch',
                    'by-room',
                    'by-movie',
                    'by-method',
                    'by-channel',
                    'by-showtime',
                    'by-genre',
                ]) {
                    const data = await report(kind)
                    assert.equal(
                        data.reduce((n, row) => n + row.total_revenue, 0),
                        242000,
                        kind,
                    )
                }
                assert.equal((await report('by-room')).length, 2)
                assert.equal((await report('by-movie'))[0].total_tickets, 3)
                assert.equal((await report('by-voucher'))[0].voucher_discount, 20000)
                assert.equal(
                    (await report('by-product')).reduce((n, row) => n + row.concession_revenue, 0),
                    77000,
                )
                assert.equal(
                    (await report('by-showtime', '&movie_id=' + movie + '&limit=1&offset=1'))[0]
                        .total_revenue,
                    92000,
                )
            },
        )
        await t.test(
            'occupancy uses show date, excludes blocked seats and includes empty shows',
            async () => {
                const shows = await get(
                    'occupancy?start_date=2026-12-20&end_date=2026-12-20',
                    'mgr',
                )
                assert.deepEqual(
                    shows.map((row) => row.occupancy_rate),
                    [0, 50],
                )
                assert.equal((await report('by-showtime', '', 'mgr'))[0].showtime_time, '15:00')
            },
        )
        await t.test(
            'manager limited on every route, admin sees active branches, deny other roles',
            async () => {
                assert.equal((await get('branches')).length, 2)
                assert.deepEqual(
                    (await get('branches', 'mgr')).map((b) => b.code),
                    ['HQ002'],
                )
                assert.equal((await get('inventory', 'mgr'))[0].stock, 3)
                assert.equal((await report('total', '', 'mgr')).total_revenue, 92000)
                assert.equal((await report('by-voucher', '', 'mgr')).length, 0)
                for (const path of [
                    'branches',
                    'inventory',
                    'occupancy',
                    'revenue/total',
                    'revenue/by-product',
                    'revenue/by-branch',
                ]) {
                    await get(path + '?branch_id=' + hq1, 'mgr', 403)
                    await get(path + '?branch_id=' + hq3, 'admin', 403)
                    await get(path, 'staff', 403)
                    await get(path, 'disabled', 403)
                    await get(path, '', 401)
                }
                await get('revenue/total?branch_id=' + hq1 + '&branch_id=' + hq2, 'admin', 400)
            },
        )
        await t.test(
            'lookup/list totals keep branch scope with multiple filters and no receipts',
            async () => {
                const empty = await get('revenue/by-branch?start_date=2027-01-01')
                assert.deepEqual(
                    empty.map((r) => [r.branch_code, r.total_revenue, r.total_bookings]),
                    [
                        ['HQ001', 0, 0],
                        ['HQ002', 0, 0],
                    ],
                )
                const combo = await report(
                    'by-product',
                    '&booking_type=OFFLINE&payment_method=CASH',
                    'mgr',
                )
                assert.deepEqual(
                    combo.map((p) => [p.product_name, p.quantity, p.concession_revenue]),
                    [['Coca-Cola M', 1, 27000]],
                )
                const list = await report('by-branch', '&limit=1')
                assert.equal(list.length, 1)
                assert.equal((await report('total', '&limit=1')).total_revenue, 242000)
            },
        )
        await t.test(
            'permission and assignment are rechecked even when reusing a session',
            async () => {
                await pool.query("DELETE FROM pg_temp.role_permissions WHERE role_id='a' AND permission_id IN ('report_export','report_compare','report_food','report_movie')")
                await get('revenue/total','admin',403)
                await get('revenue/by-product?branch_id='+hq1,'admin',403)
                await get('revenue/by-movie?branch_id='+hq1,'admin',403)
                await get('revenue/time?branch_id='+hq1+'&format=xlsx','admin',403)
                await pool.query('DELETE FROM pg_temp.role_permissions')
                await get('revenue/total','admin',403)
                await get('revenue/total', 'mgr', 403)
                await pool.query(
                    "INSERT INTO pg_temp.role_permissions(role_id,permission_id) VALUES('m','rv')",
                )
                await pool.query('DELETE FROM pg_temp.staff_branch_assignments')
                await get('revenue/total', 'mgr', 403)
            },
        )
    },
)
