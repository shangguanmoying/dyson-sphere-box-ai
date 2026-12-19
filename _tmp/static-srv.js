const http=require('http'),fs=require('fs'),path=require('path');
const root=process.argv[2];
const types={'.webp':'image/webp','.png':'image/png','.js':'text/javascript','.css':'text/css','.json':'application/json','.html':'text/html','.woff2':'font/woff2','.ttf':'font/ttf'};
http.createServer((req,res)=>{let p=decodeURIComponent(req.url.split('?')[0]);if(p==='/')p='/index.html';let fp=path.join(root,p);fs.readFile(fp,(e,data)=>{if(e){res.statusCode=404;res.end();return}res.setHeader('Content-Type',types[path.extname(fp)]||'application/octet-stream');res.end(data)})}).listen(18933,'127.0.0.1',()=>console.log('up'));
