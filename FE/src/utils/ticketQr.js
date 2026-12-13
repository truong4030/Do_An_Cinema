// Local QR encoder for ASCII ticket/pickup UUIDs. Version 3-L, byte mode,
// single Reed-Solomon block, mask 0. No external service or tracking URL.
export function qrMatrix(value) {
 const bytes=Array.from(value,c=>c.charCodeAt(0))
 if(bytes.length<1||bytes.length>53||bytes.some(b=>b>127))throw new Error('Mã QR không hợp lệ')
 const bits=[]
 const put=(n,len)=>{for(let i=len-1;i>=0;i--)bits.push((n>>>i)&1)}
 put(4,4);put(bytes.length,8);bytes.forEach(b=>put(b,8))
 put(0,Math.min(4,440-bits.length))
 while(bits.length%8)bits.push(0)
 const data=[]
 for(let i=0;i<bits.length;i+=8)data.push(bits.slice(i,i+8).reduce((a,b)=>a*2+b,0))
 for(let i=0;data.length<55;i++)data.push(i%2?0x11:0xec)
 const mul=(a,b)=>{let n=0;while(b){if(b&1)n^=a;b>>>=1;a<<=1;if(a&256)a^=0x11d}return n}
 let poly=[1],root=1
 for(let i=0;i<15;i++){const next=Array(poly.length+1).fill(0);poly.forEach((v,j)=>{next[j]^=v;next[j+1]^=mul(v,root)});poly=next;root=mul(root,2)}
 const remainder=[...data,...Array(15).fill(0)]
 for(let i=0;i<data.length;i++){const factor=remainder[i];poly.forEach((p,j)=>{remainder[i+j]^=mul(p,factor)})}
 const words=[...data,...remainder.slice(55)]
 const n=29,m=Array.from({length:n},()=>Array(n).fill(null))
 const set=(x,y,v)=>{if(x>=0&&y>=0&&x<n&&y<n)m[y][x]=Number(Boolean(v))}
 for(let i=0;i<n;i++){set(6,i,i%2===0);set(i,6,i%2===0)}
 for(const [cx,cy] of [[3,3],[25,3],[3,25]])for(let y=-4;y<=4;y++)for(let x=-4;x<=4;x++){const d=Math.max(Math.abs(x),Math.abs(y));set(cx+x,cy+y,d!==2&&d!==4)}
 for(let y=-2;y<=2;y++)for(let x=-2;x<=2;x++)set(22+x,22+y,Math.max(Math.abs(x),Math.abs(y))!==1)
 const format=0x77c4,bit=i=>(format>>>i)&1
 for(let i=0;i<6;i++)set(8,i,bit(i))
 set(8,7,bit(6));set(8,8,bit(7));set(7,8,bit(8))
 for(let i=9;i<15;i++)set(14-i,8,bit(i))
 for(let i=0;i<8;i++)set(n-1-i,8,bit(i))
 for(let i=8;i<15;i++)set(8,n-15+i,bit(i))
 set(8,n-8,1)
 let k=0
 for(let right=n-1;right>=1;right-=2){
  if(right===6)right=5
  for(let v=0;v<n;v++){const y=((right+1)&2)===0?n-1-v:v
   for(let j=0;j<2;j++){const x=right-j;if(m[y][x]!==null)continue
    const b=k<words.length*8?(words[k>>>3]>>>(7-(k&7)))&1:0
    set(x,y,b^Number((x+y)%2===0));k++
   }
  }
 }
 if(k!==567)throw new Error('Lỗi cấu trúc QR')
 return m
}
export function qrSvg(value) {
 const matrix=qrMatrix(value)
 const path=matrix.flatMap((row,y)=>row.map((v,x)=>v?'M'+(x+4)+' '+(y+4)+'h1v1h-1z':'')).join('')
 return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 37 37" width="132" height="132" role="img" aria-label="Mã QR" shape-rendering="crispEdges"><rect width="37" height="37" fill="white"/><path fill="black" d="'+path+'"/></svg>'
}
