#!/usr/bin/env python3
"""Checks the file attachment feature end to end on a running stack, without a browser.

Start the stack first (e2e/scripts/start-stack.sh): it switches attachments on and stores files in /tmp/primus-e2e/uploads.
This script then goes through the website's own routes, exactly as a browser would: a visitor uploads a file and sends an
inquiry; a sales person signs in, sees the file, downloads it; an admin erases it. It also checks what ends up on disk, the
headers a download carries, and that the anti-forgery rules block a forged erase.
It sends test data only; run it against the throwaway database that start-stack.sh creates, never a real one.
Exit status 0 means everything passed.
"""
import urllib.request, urllib.error, urllib.parse, json, uuid, os, pathlib, http.cookiejar, re, sys
WEB="http://localhost:3000"; UP="/tmp/primus-e2e/uploads"
fails=[]
def check(c,m):
    print(("  ok   " if c else "  FAIL ")+m)
    if not c: fails.append(m)
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*a,**k): return None
jar=http.cookiejar.CookieJar()
op=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar), NoRedirect)
COOKIE={"v":None}
def login(who):
    r=urllib.request.Request("http://localhost:8080/api/v1/dev/login",method="POST",data=json.dumps({"email":f"e2e-{who}@test.local"}).encode(),headers={"Content-Type":"application/json"})
    COOKIE["v"]=json.load(urllib.request.urlopen(r))["data"]["accessToken"]
def req(method,path,body=None,ctype=None,headers=None,raw=False):
    r=urllib.request.Request(WEB+path,method=method,data=body)
    if COOKIE["v"]: r.add_header("Cookie","pm_session="+COOKIE["v"])
    if ctype: r.add_header("Content-Type",ctype)
    for k,v in (headers or {}).items(): r.add_header(k,v)
    try: resp=op.open(r)
    except urllib.error.HTTPError as e: resp=e
    data=resp.read()
    try: j=json.loads(data) if not raw else None
    except Exception: j=None
    return resp.status, dict(resp.headers), (data if raw else j), data
def mp(parts):
    b="----c"+uuid.uuid4().hex; out=b""
    for name,fn,data in parts:
        out+=f'--{b}\r\nContent-Disposition: form-data; name="{name}"'.encode()
        out+=(f'; filename="{fn}"\r\nContent-Type: application/octet-stream'.encode() if fn else b"")+b"\r\n\r\n"+data+b"\r\n"
    return f"multipart/form-data; boundary={b}", out+f"--{b}--\r\n".encode()
PDF=b"%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n"
tag=uuid.uuid4().hex[:8]

print("1. visitor side, through the website")
s,h,j,_=req("GET","/api/uploads/config"); check(s==200 and j["data"]["enabled"] is True and j["data"]["maxFiles"]==3, f"config on: {j}")
s,h,html,raw=req("GET","/start-a-project",raw=True); check(s==200 and b"Send inquiry" in raw, "the start-a-project page loads")
ct,b=mp([("file","Project brief.pdf",PDF),("role",None,b"admin")]); s,h,j,_=req("POST","/api/uploads",b,ct)
check(s==201 and j["data"]["kind"]=="pdf" and j["data"]["name"]=="Project brief.pdf", f"upload via website: {s} {j}"); up=j["data"]["id"]
ct,b=mp([("file","tool.pdf",b"MZ\x90\x00 not a pdf")]); s,h,j,_=req("POST","/api/uploads",b,ct); check(s==422, f"fake pdf refused through the website: {s} {j}")
ct,b=mp([("file","big.pdf",b"%PDF-1.4\n"+b"x"*(4*1024*1024+10))]); s,h,j,_=req("POST","/api/uploads",b,ct); check(s==413, f"4 MB+ refused: {s}")
s,h,j,_=req("POST","/api/uploads",b"{}","application/json"); check(s==400, f"JSON instead of a file refused: {s}")
inq={"fullName":"Chain Tester","email":f"chain-{tag}@example.com","description":"We need a customer portal for our clinics in Mombasa.","consent":True,"attachmentIds":[up]}
s,h,j,_=req("POST","/api/inquiries",json.dumps(inq).encode(),"application/json"); check(s==201, f"inquiry with attachment: {s} {j}"); ref=j["data"]["reference"] if s==201 else ""
s,h,j,_=req("POST","/api/inquiries",json.dumps({**inq,"email":f"chain2-{tag}@example.com"}).encode(),"application/json"); check(s==422 and "attachmentIds" in j["error"]["fields"], f"reusing the file is refused: {s} {j}")
s,h,j,_=req("POST","/api/inquiries",json.dumps({**inq,"attachmentIds":["nope"]}).encode(),"application/json"); check(s==422, f"bad id refused by the website: {s}")

print("2. staff side, through the website's admin")
login("sales")
s,h,j,_=req("GET",f"/api/admin/leads?q=chain-{tag}"); lead=j["data"][0]["id"] if s==200 and j["data"] else ""; check(bool(lead), "the lead is listed")
s,h,j,_=req("GET",f"/api/admin/leads/{lead}"); files=j["data"]["attachments"]
check(len(files)==1 and files[0]["id"]==up and files[0]["name"]=="Project brief.pdf", f"lead lists its file: {files}")
s,h,html,raw=req("GET",f"/admin/leads/{lead}",raw=True); page=raw.decode()
check(s==200 and "Attached files" in page and "Project brief.pdf" in page and f"/api/admin/uploads/{up}/download" in page, "the admin lead page shows the file with a download link")
check(b'aria-label="Erase ' not in raw, "sales does not see an Erase button")
s,h,data,raw=req("GET",f"/api/admin/uploads/{up}/download",raw=True)
check(s==200 and raw==PDF, f"downloaded bytes identical to the upload ({len(raw)} bytes)")
hl={k.lower():v for k,v in h.items()}
check(hl.get("content-disposition","").startswith("attachment") and hl.get("x-content-type-options")=="nosniff" and hl.get("content-security-policy")=="default-src 'none'; sandbox" and "no-store" in hl.get("cache-control",""), f"download headers: {hl.get('content-disposition')} | {hl.get('content-security-policy')}")
s2,h2,_,_=req("GET","/services",raw=True); check("script-src 'self'" in {k.lower():v for k,v in h2.items()}.get("content-security-policy",""), "ordinary pages still get the normal site policy")
on_disk=list(pathlib.Path(UP).rglob("*.pdf")); check(len(on_disk)==1, f"exactly one stored file on disk: {[p.name for p in on_disk]}")
check(not any("Project" in p.name or "brief" in p.name for p in on_disk), "the stored name is random, not the visitor's name")
s,h,j,_=req("POST",f"/api/admin/uploads/{up}/erase",b"{}","application/json",{"X-Requested-With":"pm-admin","Origin":WEB}); check(s==403, f"sales cannot erase: {s}")
s,h,_,_=req("GET","/api/admin/uploads/not-an-id/download"); check(s==404, f"bad id is 404: {s}")

print("3. an admin erases it")
login("admin")
s,h,html,raw=req("GET",f"/admin/leads/{lead}",raw=True); check(b'aria-label="Erase Project brief.pdf"' in raw, "admin sees the erase button")
s,h,j,_=req("POST",f"/api/admin/uploads/{up}/erase",b"{}","application/json",{"X-Requested-With":"pm-admin","Origin":"https://evil.example"}); check(s==403, f"erase from another site is blocked (anti-forgery): {s}")
s,h,j,_=req("POST",f"/api/admin/uploads/{up}/erase",b"{}","application/json",{"Origin":WEB}); check(s==403, f"erase without the custom header is blocked (anti-forgery): {s}")
check(len(list(pathlib.Path(UP).rglob("*.pdf")))==1, "blocked erase attempts left the file in place")
s,h,j,_=req("POST",f"/api/admin/uploads/{up}/erase",b"{}","application/json",{"X-Requested-With":"pm-admin","Origin":WEB}); check(s==200 and j["data"]["erased"] is True, f"erased: {s} {j}")
check(list(pathlib.Path(UP).rglob("*.pdf"))==[], "the stored file is gone from disk")
s,h,html,raw=req("GET",f"/admin/leads/{lead}",raw=True); check(b"Project brief.pdf" not in raw, "the page no longer lists it")
s,h,j,_=req("GET",f"/api/admin/leads/{lead}"); acts=[a["action"] for a in j["data"]["activity"]]
check("attachment.downloaded" in acts and "attachment.erased" in acts, f"activity shows download and erase: {acts}")
print("\nRESULT:", "ALL PASSED" if not fails else f"{len(fails)} FAILED")
sys.exit(1 if fails else 0)
