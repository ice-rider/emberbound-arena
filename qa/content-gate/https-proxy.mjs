// Test fixture only. WebKit does not accept a Secure guest cookie over the HTTP
// IP loopback used by our Chromium/CDP suite. Exercise the real Go API and its
// unchanged Secure cookie over a browser-facing HTTPS loopback instead.
import {createServer} from "node:https";
import {request} from "node:http";
import {mkdtempSync,readFileSync,rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {execFileSync} from "node:child_process";

const host="127.0.0.1",tlsPort=4225,apiPort=4224;
const tmp=mkdtempSync(join(tmpdir(),"ember-wave2-tls-"));
process.once("exit",()=>rmSync(tmp,{recursive:true,force:true}));
const key=join(tmp,"key.pem"),cert=join(tmp,"cert.pem");
execFileSync("openssl",["req","-x509","-newkey","rsa:2048","-nodes","-days","1","-subj","/CN=localhost","-addext","subjectAltName=IP:127.0.0.1","-keyout",key,"-out",cert],{stdio:"pipe"});
const server=createServer({key:readFileSync(key),cert:readFileSync(cert)},(req,res)=>{
 if(req.headers.host!==host+":"+tlsPort){
  res.writeHead(400);res.end("Invalid fixture Host");return;
 }
 // Preserve the actual Host, Origin, Cookie and response Set-Cookie exactly;
 // API sameSiteWrite compares Origin.Host with the request Host.
 const upstream=request({hostname:host,port:apiPort,path:req.url,method:req.method,headers:req.headers},reply=>{
  res.writeHead(reply.statusCode,reply.headers);
  reply.on("error",()=>res.destroy());reply.pipe(res);
 });
 upstream.setTimeout(15000,()=>upstream.destroy(Error("Go fixture timeout")));
 upstream.on("error",()=>{if(res.headersSent)res.destroy();else{res.writeHead(502);res.end("Go fixture unavailable")}});
 req.on("aborted",()=>upstream.destroy());
 res.on("close",()=>{if(!res.writableFinished)upstream.destroy()});
 req.pipe(upstream);
});
server.on("error",e=>{console.error("HTTPS fixture failed:",e.message);process.exit(1)});
server.listen(tlsPort,host,()=>console.log("HTTPS loopback forwarding to real Go API"));
function stop(){server.close(()=>process.exit(0));server.closeAllConnections()}
process.once("SIGTERM",stop);
process.once("SIGINT",stop);
