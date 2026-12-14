# Uydurma test verisi: 1356 satır (gerçek teklif verisi DEĞİL).
import random, openpyxl
from decimal import Decimal as D, ROUND_HALF_UP
random.seed(1)
H = ["Kategori","Poz No","Tanım","Birim","Miktar","Birim Fiyat","Para Birimi","Açıklama"]
K = ["Mimari","Betonarme","Cephe","Çatı","Mekanik","Elektrik","Peyzaj","Diğer"]
wb = openpyxl.Workbook(); ws = wb.active; ws.append(H); total = D(0)
for i in range(1356):
    q = D(random.randint(1, 99999)) / 100; p = D(random.randint(1, 999999)) / 100
    total += (q * p).quantize(D("0.01"), ROUND_HALF_UP)
    ws.append([K[i % 8], f"T.{i}", f"Test kalemi {i}", "m²", float(q), float(p), "TRY", "test"])
wb.save("/tmp/buyuk.xlsx")
open("/tmp/buyuk.txt", "w").write(f"{total:.2f}")
open("/tmp/kucuk.csv", "w", encoding="utf-8").write(
    ",".join(H) + "\n" + "Mekanik,A.1,Yeni kalem,m²,215.55,10.35,TRY,\n")
