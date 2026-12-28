// İdareden gelen ödemenin durumu. İleri tarihli ödeme henüz tahsil edilmemiştir.
type Kayit = { gelen_odeme_tarihi?: string | null };

export function tahsilEdildi(k: Kayit): boolean {
  // sv-SE: yerel güne göre YYYY-MM-DD
  return !!k.gelen_odeme_tarihi && k.gelen_odeme_tarihi.slice(0, 10) <= new Date().toLocaleDateString("sv-SE");
}

export function odemeEtiketi(k: Kayit): string {
  if (tahsilEdildi(k)) return "✓ Tahsil edildi";
  if (!k.gelen_odeme_tarihi) return "Ödeme bekliyor";
  return `Ödeme bekleniyor: ${k.gelen_odeme_tarihi.slice(0, 10).split("-").reverse().join(".")}`;
}
