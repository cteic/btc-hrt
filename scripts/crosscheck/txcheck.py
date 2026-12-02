import hashlib, sys, json
def h(b): return hashlib.sha256(hashlib.sha256(b).digest()).digest()[::-1].hex()
def vi(b,i):
    x=b[i]
    if x<0xfd: return x,i+1
    n={0xfd:2,0xfe:4,0xff:8}[x]; return int.from_bytes(b[i+1:i+1+n],'little'),i+1+n
def parse(hx):
    b=bytes.fromhex(hx); i=4; seg=False
    if b[4]==0 and b[5]==1: seg=True; i=6
    start=i
    n,i=vi(b,i); ins=[]
    for _ in range(n):
        txid=b[i:i+32][::-1].hex(); vout=int.from_bytes(b[i+32:i+36],'little'); i+=36
        l,i=vi(b,i); i+=l; seq=int.from_bytes(b[i:i+4],'little'); i+=4; ins.append((txid,vout,hex(seq)))
    n,i=vi(b,i); outs=[]
    for _ in range(n):
        v=int.from_bytes(b[i:i+8],'little'); i+=8; l,i=vi(b,i); outs.append((v,b[i:i+l].hex())); i+=l
    end=i
    if seg:
        for _ in ins:
            k,i=vi(b,i)
            for _ in range(k): l,i=vi(b,i); i+=l
    lt=int.from_bytes(b[i:i+4],'little'); assert i+4==len(b)
    stripped=b[:4]+b[start:end]+b[i:i+4]
    w=len(stripped)*3+len(b)
    return dict(txid=h(stripped),wtxid=h(b),size=len(b),stripped=len(stripped),weight=w,vsize=(w+3)//4,locktime=lt,ins=ins,outs=outs)
print(json.dumps(parse(sys.argv[1]),indent=1))
