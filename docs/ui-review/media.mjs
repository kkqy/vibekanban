import {readFileSync} from 'node:fs'
const data=(type,path)=>'data:'+type+';base64,'+readFileSync(new URL(path,import.meta.url)).toString('base64')
// 简短的导出完成提示音。
const rate=16000
const wav=Buffer.alloc(44+rate*2)
wav.write('RIFF',0);wav.writeUInt32LE(wav.length-8,4);wav.write('WAVEfmt ',8)
wav.writeUInt32LE(16,16);wav.writeUInt16LE(1,20);wav.writeUInt16LE(1,22)
wav.writeUInt32LE(rate,24);wav.writeUInt32LE(rate*2,28);wav.writeUInt16LE(2,32)
wav.writeUInt16LE(16,34);wav.write('data',36);wav.writeUInt32LE(rate*2,40)
for(let i=0;i<rate;i++){
  const t=i/rate
  const ping=Math.sin(Math.PI*2*790*t)+.24*Math.sin(Math.PI*2*1580*t)
  wav.writeInt16LE(7500*ping*Math.min(1,t*180)*Math.exp(-8*t),44+2*i)
}
export const media={binary:'data:application/zip;base64,UEsDBBQAAAAAAM9EnV2dZ1TMPQAAAD0AAAAKAAAAb3JkZXJzLmNzdu+7v+iuouWNleWPtyzlrp7ku5jph5Hpop0s6K6i5Y2V54q25oCBDQoxMDAwMSwxMzgs5bey5a6M5oiQDQpQSwECFAMUAAAAAADPRJ1dnWdUzD0AAAA9AAAACgAAAAAAAAAAAAAAgAEAAAAAb3JkZXJzLmNzdlBLBQYAAAAAAQABADgAAABlAAAAAAA=',image:data('image/svg+xml','../../web/welcome.svg'),video:data('video/webm','export.webm'),audio:'data:audio/wav;base64,'+wav.toString('base64')}
