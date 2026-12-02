import sys
CH="qpzry9x8gf2tvdw0s3jn54khce6mua7l"
def pm(v):
    g=[0x3b6a57b2,0x26508e6d,0x1ea119fa,0x3d4233dd,0x2a1462b3];c=1
    for x in v:
        b=c>>25;c=(c&0x1ffffff)<<5^x
        for i in range(5): c^=g[i] if (b>>i)&1 else 0
    return c
def enc(hrp,ver,prog):
    acc=0;bits=0;d=[ver]
    for x in prog:
        acc=acc<<8|x;bits+=8
        while bits>=5: bits-=5;d.append(acc>>bits&31)
    if bits: d.append(acc<<(5-bits)&31)
    ex=[ord(c)>>5 for c in hrp]+[0]+[ord(c)&31 for c in hrp]
    p=pm(ex+d+[0]*6)^0x2bc830a3
    return hrp+"1"+"".join(CH[c] for c in d+[(p>>5*(5-i))&31 for i in range(6)])
spk=bytes.fromhex(sys.argv[2]); print(enc(sys.argv[1],1,spk[2:]))
