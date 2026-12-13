import { qrMatrix } from '../../utils/ticketQr'

// The server supplies the existing UUID; rendering never generates a new code.
export default function TicketQr({value,size=100,label='Mã QR'}){
 if(!value)return null
 const matrix=qrMatrix(value)
 const path=matrix.flatMap((row,y)=>row.map((v,x)=>v?'M'+(x+4)+' '+(y+4)+'h1v1h-1z':'')).join('')
 return <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 37 37" width={size} height={size} role="img" aria-label={label} shapeRendering="crispEdges"><rect width="37" height="37" fill="white"/><path fill="black" d={path}/></svg>
}
