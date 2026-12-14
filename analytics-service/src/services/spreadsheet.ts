import { strToU8, zipSync } from 'fflate'

const titles: Record<string, string> = {
    time_period:'Kỳ', branch_code:'Mã rạp', branch_name:'Rạp', movie_title:'Phim', genre:'Thể loại',
    showtime_date:'Ngày chiếu', showtime_time:'Giờ', room_number:'Phòng', total_bookings:'Số đơn',
    total_tickets:'Số vé', total_revenue:'Doanh thu (đ)', ticket_revenue:'Tiền vé (đ)',
    concession_revenue:'Bỏng nước (đ)', gross_ticket_revenue:'Giá vé gốc (đ)', avg_booking_value:'Trung bình mỗi đơn',
    avg_ticket_price:'Giá vé trung bình', voucher_discount:'Giảm giá (đ)', voucher_bookings:'Đơn có ưu đãi',
    voucher_code:'Mã ưu đãi', booking_type:'Kênh', payment_method:'Hình thức thanh toán', movie_count:'Số phim',
    product_name:'Sản phẩm', quantity:'Đã bán', stock:'Tồn', price:'Giá', category:'Nhóm', active:'Đang bán',
    sold_seats:'Ghế đã bán', sellable_seats:'Ghế kinh doanh', occupancy_rate:'Lấp đầy (%)',
    period_start:'Từ ngày', period_end:'Đến ngày',
}

// Only export columns from the permission-filtered query. All text is stored as
// inline strings, including a film name or voucher starting with a formula sign.
export function spreadsheet(rows: Record<string, unknown>[], sites: string, start?: string, end?: string) {
    const columns = Object.keys(rows[0] || {}).filter(k => !k.endsWith('_id'))
    const xml = (value: unknown) => String(value ?? '').replace(/[\u0000-\u0008\u000B\u000C\u000E-\u001F]/g,'')
        .replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;')
    const table = [
        ['HQ Cinema', sites, start ?? '', end ?? ''],
        columns.length ? columns.map(k=>titles[k] || k) : ['Không có dữ liệu'],
        ...rows.map(r=>columns.map(k=>r[k])),
    ]
    const cells = table.map(row=>'<row>'+row.map(v=>typeof v === 'number' && Number.isFinite(v)
        ? `<c><v>${v}</v></c>`
        : `<c t="inlineStr"><is><t>${xml(v)}</t></is></c>`).join('')+'</row>').join('')
    const ns = 'http://schemas.openxmlformats.org'
    const main = ns+'/spreadsheetml/2006/main'
    const links = ns+'/officeDocument/2006/relationships'
    const relationship = (type: string,target:string) => strToU8(`<Relationships xmlns="${ns}/package/2006/relationships"><Relationship Id="rId1" Type="${links}/${type}" Target="${target}"/></Relationships>`)
    return Buffer.from(zipSync({
        '[Content_Types].xml': strToU8(`<Types xmlns="${ns}/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`),
        '_rels/.rels': relationship('officeDocument','xl/workbook.xml'),
        'xl/workbook.xml': strToU8(`<workbook xmlns="${main}" xmlns:r="${links}"><sheets><sheet name="Báo cáo" sheetId="1" r:id="rId1"/></sheets></workbook>`),
        'xl/_rels/workbook.xml.rels': relationship('worksheet','worksheets/sheet1.xml'),
        'xl/worksheets/sheet1.xml':strToU8(`<worksheet xmlns="${main}"><cols><col min="1" max="32" width="25" customWidth="1"/></cols><sheetData>${cells}</sheetData></worksheet>`),
    }))
}
