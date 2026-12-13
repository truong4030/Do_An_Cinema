import {qrMatrix,qrSvg} from './ticketQr'

test.each([
 ['12345678-1234-4234-8234-123456789abc',0xaf2110f5],
 ['87654321-4321-4321-8321-abcdef123456',0x8c6bd4c3]
])('matches independent QR v3-L byte-mode reference for %s',(id,expected)=>{
 const matrix=qrMatrix(id)
 expect(matrix.length).toBe(29)
 let hash=2166136261
 for(const row of matrix)for(const value of row)hash=Math.imul(hash^value,16777619)>>>0
 expect(hash).toBe(expected)
 expect(qrSvg(id)).toContain('viewBox="0 0 37 37"')
})
test('rejects invalid QR payloads',()=>{
 expect(()=>qrMatrix('')).toThrow()
 expect(()=>qrMatrix('a'.repeat(54))).toThrow()
 expect(()=>qrMatrix('mã')).toThrow()
})
