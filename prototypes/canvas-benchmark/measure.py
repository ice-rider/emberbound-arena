"""Real Chromium rAF timings. Run: CHROMIUM=/path/to/chrome python3 measure.py"""
import collections, functools, gzip, hashlib, json, math, os, pathlib, platform, threading
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from importlib.metadata import version
from playwright.sync_api import sync_playwright

HERE = pathlib.Path(__file__).resolve().parent
def percentile(values, q):
    return round(sorted(values)[math.ceil(len(values)*q)-1], 3)
class Static(SimpleHTTPRequestHandler):
    def end_headers(self):
        self.send_header("Cache-Control", "public, max-age=3600")
        super().end_headers()
    def log_message(self, *args):
        pass
def load_info(page):
    return page.evaluate("""() => {
      const nav=performance.getEntriesByType('navigation')[0];
      const mod=performance.getEntriesByType('resource').find(e=>e.name.endsWith('scene.mjs'));
      return {loadEventEndMs:nav.loadEventEnd,htmlTransferBytes:nav.transferSize,moduleTransferBytes:mod.transferSize};
    }""")
def probe(browser,url,w,h,dpr):
    ctx=browser.new_context(viewport={"width":w,"height":h},device_scale_factor=dpr)
    page=ctx.new_page()
    page.goto(url, wait_until='load')
    cold=load_info(page)
    page.close()
    page=ctx.new_page(); page.goto(url, wait_until='load')
    warm=load_info(page)
    assert cold["moduleTransferBytes"]>0 and warm["moduleTransferBytes"]==0, (cold,warm)
    result=page.evaluate("""() => benchmark.result() || new Promise(resolve =>
      window.addEventListener('benchmark-done',()=>resolve(benchmark.result()),{once:true}))""")
    ctx.close()
    periods=result.pop("intervals"); draw=result.pop("drawCosts")
    assert result["elapsed"]>=30000 and len(periods)>1 and result["sprites"]==10
    assert result["backing"]==[round(w*min(dpr,2)),round(h*min(dpr,2))]
    return {**result,"cold":cold,"warm":warm,"frameCount":len(periods),
            "intervalMs":{"p50":percentile(periods,.50),"p95":percentile(periods,.95),"max":max(periods)},
            "drawSubmissionMs":{"p50":percentile(draw,.50),"p95":percentile(draw,.95)},
            "frameIntervalHistogramTenthsMs":dict(sorted(collections.Counter(round(v*10) for v in periods).items()))}
def main():
    http=ThreadingHTTPServer(("127.0.0.1",0),functools.partial(Static,directory=str(HERE)))
    threading.Thread(target=http.serve_forever,daemon=True).start()
    try:
        with sync_playwright() as pw:
            browser=pw.chromium.launch(executable_path=os.environ.get("CHROMIUM"),args=["--disable-gpu"],
                                       headless=True)
            data={"environment":{"os":platform.system()+" "+platform.machine(),"browser":browser.version,
                  "gpuFlag":"--disable-gpu","playwright":version("playwright")}, "bundle":{}, "runs":[]}
            for f in ["index.html","scene.mjs"]:
                buf=(HERE/f).read_bytes(); data["bundle"][f]={"bytes":len(buf),"gzip9Bytes":len(gzip.compress(buf,mtime=0)),"sha256":hashlib.sha256(buf).hexdigest()}
            if pathlib.Path("/proc/cpuinfo").exists():
                info=pathlib.Path("/proc/cpuinfo").read_text().splitlines()
                data["environment"]["cpu"]=next((s.split(":",1)[1].strip() for s in info if s.startswith("model name")),"unknown")
            if hasattr(os,"sched_getaffinity"): data["environment"]["availableLogicalCpus"]=len(os.sched_getaffinity(0))
            if pathlib.Path("/proc/meminfo").exists():
                data["environment"]["hostVisibleMemTotal"]=pathlib.Path("/proc/meminfo").read_text().splitlines()[0].split(":",1)[1].strip()
            for w,h,r in [(360,800,3),(1366,768,1)]:
                data["runs"].append(probe(browser,f"http://127.0.0.1:{http.server_port}/index.html",w,h,r))
            browser.close()
        print(json.dumps(data,indent=2,sort_keys=True))
    finally: http.shutdown()
if __name__=="__main__": main()
