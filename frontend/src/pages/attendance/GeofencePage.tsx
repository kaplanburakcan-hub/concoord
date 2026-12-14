import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import markerIcon2x from "leaflet/dist/images/marker-icon-2x.png";
import markerIcon from "leaflet/dist/images/marker-icon.png";
import markerShadow from "leaflet/dist/images/marker-shadow.png";
import { api } from "../../api/client";
import { useProjects, type Project } from "../ProjectContext";
import { koordinatAyikla, projeNoktasi, type Nokta } from "../../lib/konum";

// Leaflet'in varsayılan marker ikon URL'leri paket-göreli yollara dayanır ve
// Vite gibi bundler'larda kırılır (bilinen bir Leaflet+bundler sorunu) —
// ikonları burada Vite'ın işlediği modül URL'leriyle elle ayarlıyoruz.
delete (L.Icon.Default.prototype as unknown as { _getIconUrl?: unknown })._getIconUrl;
L.Icon.Default.mergeOptions({ iconRetinaUrl: markerIcon2x, iconUrl: markerIcon, shadowUrl: markerShadow });

type Geofence = {
  id: string; project_id: string; name: string;
  center_lat: number; center_lng: number; radius_m: number; is_active: boolean; created_at: string;
};

const TURKIYE_CENTER: [number, number] = [39.0, 35.0];

export default function GeofencePage() {
  const { current, loading: projelerYukleniyor } = useProjects();
  const [list, setList] = useState<Geofence[]>([]);
  const [loading, setLoading] = useState(true);
  const [showForm, setShowForm] = useState(false);

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current?.id]);

  async function load() {
    if (!current?.id) return;
    setLoading(true);
    try {
      const res = await api<{ geofences: Geofence[] }>(`/projects/${current.id}/geofences`, { projectId: current.id });
      setList(res.geofences);
    } finally {
      setLoading(false);
    }
  }

  if (!current) return <div className="p-8 text-beton-400">{projelerYukleniyor ? "Yükleniyor…" : "Proje seçilmedi."}</div>;

  return (
    <div>
      <div className="flex items-center gap-3">
        <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Şantiye Sınırları</h1>
        <button
          onClick={() => setShowForm((v) => !v)}
          className="ml-auto rounded-md bg-emniyet-500 hover:bg-emniyet-600 text-white-solid font-semibold px-3 py-1.5 text-sm transition"
        >
          {showForm ? "Kapat" : "+ Yeni Sınır"}
        </button>
      </div>
      <p className="mt-1 text-sm text-beton-400 max-w-2xl">
        PDKS/GPS puantaj için giriş-çıkış kontrolü yapılacak şantiye sınırlarını tanımlayın. Bu sınırın dışından
        yapılan kayıtlar reddedilmez, yalnızca şef onayına düşecek şekilde işaretlenir.
      </p>

      {showForm && (
        <NewGeofenceForm key={current.id} project={current} onCreated={() => { setShowForm(false); load(); }} />
      )}

      <div className="mt-4 flex flex-col gap-2.5">
        {loading ? (
          <p className="text-beton-400 text-sm px-4 py-6 text-center">Yükleniyor…</p>
        ) : list.length === 0 ? (
          <p className="text-beton-400 text-sm px-4 py-6 text-center">Henüz şantiye sınırı tanımlanmamış.</p>
        ) : (
          list.map((g) => (
            <div key={g.id} className="rounded-lg border border-beton-800 bg-beton-900 px-4 py-3 flex items-center gap-4">
              <div className="flex-1 min-w-0">
                <p className="text-beton-100 font-medium truncate">{g.name}</p>
                <p className="text-xs text-beton-400 font-mono">
                  {g.center_lat.toFixed(5)}, {g.center_lng.toFixed(5)} · {g.radius_m} m yarıçap
                </p>
              </div>
              <span
                className={`text-xs font-medium px-2 py-0.5 rounded-full border shrink-0 ${
                  g.is_active ? "bg-green-500/15 text-green-300 border-green-500/40" : "bg-beton-800 text-beton-400 border-beton-700"
                }`}
              >
                {g.is_active ? "Aktif" : "Pasif"}
              </span>
              <Link
                to={`/proje/pdks-pano?geofence=${g.id}`}
                className="text-xs font-semibold shrink-0 whitespace-nowrap hover:underline"
                style={{ color: "var(--group-accent)" }}
              >
                QR Pano Aç →
              </Link>
            </div>
          ))
        )}
      </div>
    </div>
  );
}

const inputCls =
  "w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500";

function NewGeofenceForm({ project, onCreated }: { project: Project; onCreated: () => void }) {
  const [name, setName] = useState("");
  const [radius, setRadius] = useState(300);
  const [center, setCenter] = useState<Nokta | null>(null);
  const [yapistir, setYapistir] = useState("");
  const [yapistirHata, setYapistirHata] = useState<string | null>(null);
  // Haritanın ve dış bağlantının açılacağı yer: projenin konumu.
  const [projeYeri, setProjeYeri] = useState<Nokta | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const mapRef = useRef<HTMLDivElement>(null);
  const mapInstance = useRef<L.Map | null>(null);
  const katman = useRef<L.LayerGroup | null>(null);

  useEffect(() => {
    if (!mapRef.current || mapInstance.current) return;
    const map = L.map(mapRef.current).setView(TURKIYE_CENTER, 6);
    L.tileLayer("https://tile.openstreetmap.org/{z}/{x}/{y}.png", {
      attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> katkıda bulunanlar',
      maxZoom: 19,
    }).addTo(map);
    katman.current = L.layerGroup().addTo(map);
    map.on("click", (e: L.LeafletMouseEvent) => {
      const p = e.latlng.wrap();
      setCenter({ lat: p.lat, lon: p.lng });
    });
    mapInstance.current = map;
    // Kutu boyutu sonradan değişirse Leaflet gri/eksik karo bırakır.
    const gozlemci = new ResizeObserver(() => map.invalidateSize());
    gozlemci.observe(mapRef.current);
    return () => {
      gozlemci.disconnect();
      map.remove();
      mapInstance.current = null;
    };
  }, []);

  useEffect(() => {
    let iptal = false;
    projeNoktasi(project).then((p) => {
      if (iptal || !p) return;
      setProjeYeri(p);
      mapInstance.current?.setView([p.lat, p.lon], project.enlem != null ? 16 : 13);
    });
    return () => { iptal = true; };
  }, [project]);

  useEffect(() => {
    const grup = katman.current;
    if (!grup) return;
    grup.clearLayers();
    if (!center) return;
    L.marker([center.lat, center.lon]).addTo(grup);
    L.circle([center.lat, center.lon], { radius, interactive: false }).addTo(grup);
  }, [center, radius]);

  function ayikla(metin: string) {
    setYapistir(metin);
    setYapistirHata(null);
    if (!metin.trim()) return;
    const p = koordinatAyikla(metin);
    if (!p) {
      setYapistirHata(/goo\.gl|maps\.app/.test(metin)
        ? "Kısa paylaşım bağlantısından konum okunamıyor. Haritada noktaya sağ tıklayıp koordinatı kopyalayın."
        : "Koordinat bulunamadı. Örnek: 39.92077, 32.85411");
      return;
    }
    setCenter(p);
    mapInstance.current?.setView([p.lat, p.lon], 17);
  }

  async function submit() {
    setErr(null);
    if (!name.trim()) {
      setErr("Sınır adı zorunlu.");
      return;
    }
    if (!center) {
      setErr("Bir merkez noktası seçin.");
      return;
    }
    setBusy(true);
    try {
      await api(`/projects/${project.id}/geofences`, {
        method: "POST", projectId: project.id,
        body: { name: name.trim(), center_lat: center.lat, center_lng: center.lon, radius_m: radius },
      });
      onCreated();
    } catch {
      setErr("Kaydedilemedi. Tekrar deneyin.");
    } finally {
      setBusy(false);
    }
  }

  const googleUrl = projeYeri
    ? `https://www.google.com/maps/@${projeYeri.lat},${projeYeri.lon},16z`
    : "https://www.google.com/maps";

  return (
    <div className="mt-4 rounded-lg border border-beton-800 bg-beton-900 p-4">
      <div className="grid gap-3 sm:grid-cols-2 mb-3">
        <div>
          <label className="block text-xs text-beton-400 mb-1">Sınır Adı</label>
          <input data-testid="sinir-adi" value={name} onChange={(e) => setName(e.target.value)} placeholder="Örn: Ana Giriş" className={inputCls} />
        </div>
        <div>
          <label className="block text-xs text-beton-400 mb-1">Yarıçap (metre)</label>
          <input type="number" min={50} max={2000} value={radius} onChange={(e) => setRadius(Number(e.target.value))} className={inputCls} />
        </div>
      </div>

      <div className="rounded-md border border-beton-800 p-3 mb-3">
        <p className="text-sm text-beton-200 font-medium">Konumu Google Haritalar'dan seçin</p>
        <ol className="mt-1 text-xs text-beton-400 list-decimal list-inside space-y-0.5">
          <li>Google Haritalar'ı açın ve şantiyeyi bulun.</li>
          <li>Noktaya sağ tıklayın, en üstteki koordinata tıklayarak kopyalayın.</li>
          <li>Buraya dönüp aşağıdaki kutuya yapıştırın.</li>
        </ol>
        <div className="mt-2 flex flex-col sm:flex-row gap-2">
          <a href={googleUrl} target="_blank" rel="noopener noreferrer"
            className="shrink-0 rounded-md border border-beton-800 px-3 py-1.5 text-sm text-beton-200 hover:border-emniyet-500 text-center">
            Google Haritalar'da aç ↗
          </a>
          <input data-testid="koordinat-yapistir" value={yapistir} onChange={(e) => ayikla(e.target.value)}
            placeholder="Koordinatı ya da harita bağlantısını yapıştırın" className={inputCls} />
        </div>
        {yapistirHata && <p className="mt-1 text-xs text-red-400">{yapistirHata}</p>}
      </div>

      <p className="text-xs text-beton-400 mb-2">Ya da aşağıdaki haritada şantiye merkezine tıklayın.</p>
      <div ref={mapRef} className="relative z-0 isolate w-full h-80 rounded-lg overflow-hidden border border-beton-800" />
      {center && (
        <p className="mt-2 text-xs font-mono text-beton-400">
          Seçilen merkez: {center.lat.toFixed(5)}, {center.lon.toFixed(5)} ·{" "}
          <a className="underline" target="_blank" rel="noopener noreferrer"
            href={`https://www.google.com/maps/search/?api=1&query=${center.lat},${center.lon}`}>
            Google Haritalar'da kontrol et
          </a>
        </p>
      )}
      {err && <p className="mt-2 text-sm text-red-400">{err}</p>}
      <button
        onClick={submit}
        disabled={busy}
        className="mt-3 rounded-md bg-emniyet-500 hover:bg-emniyet-600 disabled:opacity-60 text-white-solid font-semibold px-4 py-1.5 text-sm transition"
      >
        {busy ? "Kaydediliyor…" : "Sınırı Kaydet"}
      </button>
    </div>
  );
}
