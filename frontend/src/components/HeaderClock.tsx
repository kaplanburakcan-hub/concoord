import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { useProjects } from "../projects/ProjectContext";
import { konumMetni, projeNoktasi } from "../lib/konum";

const AYLAR = [
  "Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran",
  "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık",
];
const GUNLER = ["Pazar", "Pazartesi", "Salı", "Çarşamba", "Perşembe", "Cuma", "Cumartesi"];

function fmt(d: Date) {
  const gun = d.getDate();
  const ay = AYLAR[d.getMonth()];
  const yil = d.getFullYear();
  const haftaGunu = GUNLER[d.getDay()];
  const ss = String(d.getHours()).padStart(2, "0");
  const dd = String(d.getMinutes()).padStart(2, "0");
  return {
    date: `${gun} ${ay} ${yil} ${haftaGunu}`,
    shortDate: `${gun} ${ay.slice(0, 3)} ${haftaGunu.slice(0, 3)}`,
    time: `${ss}:${dd}`,
  };
}

type Weather = { tempC: number; code: number; humidity: number; windKmh: number } | null;

// Konum → koordinat ve hava durumu, aynı konum için sık sık yeniden
// sorgulanmasın diye modül seviyesinde (bileşen ömrünü aşan) önbelleklenir.
const weatherCache = new Map<string, { data: Weather; at: number }>();
const CACHE_MS = 20 * 60 * 1000;

async function fetchWeather(lat: number, lon: number): Promise<Weather> {
  try {
    const res = await fetch(
      `https://api.open-meteo.com/v1/forecast?latitude=${lat}&longitude=${lon}&current=temperature_2m,relative_humidity_2m,weather_code,wind_speed_10m`
    );
    const j = await res.json();
    const c = j?.current;
    if (!c) return null;
    return {
      tempC: Math.round(c.temperature_2m),
      code: c.weather_code,
      humidity: Math.round(c.relative_humidity_2m),
      windKmh: Math.round(c.wind_speed_10m),
    };
  } catch {
    return null;
  }
}

function IconSun() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" width="100%" height="100%">
      <circle cx="12" cy="12" r="4.5" />
      <path d="M12 2.5v2.5M12 19v2.5M4.2 4.2l1.8 1.8M18 18l1.8 1.8M2.5 12H5M19 12h2.5M4.2 19.8 6 18M18 6l1.8-1.8" />
    </svg>
  );
}
function IconCloudSun() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" width="100%" height="100%">
      <path d="M9 3.5v2M4.4 6l1.4 1.4M3 11h2" />
      <circle cx="9" cy="9" r="3" />
      <path d="M6.5 19h10.8a3.7 3.7 0 0 0 .5-7.36A5 5 0 0 0 8.3 13" />
    </svg>
  );
}
function IconCloud() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" width="100%" height="100%">
      <path d="M6.5 19h10.8a3.7 3.7 0 0 0 .5-7.36A6 6 0 0 0 6.2 13.1 4 4 0 0 0 6.5 19z" />
    </svg>
  );
}
function IconFog() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" width="100%" height="100%">
      <path d="M4 9.5h10.5a3.6 3.6 0 1 0-.5-7.1A5 5 0 0 0 5.3 5.6" />
      <path d="M3 14h18M3 18h18" />
    </svg>
  );
}
function IconRain() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" width="100%" height="100%">
      <path d="M6.5 15.5h10.8a3.7 3.7 0 0 0 .5-7.36 6 6 0 0 0-11.6-1.4A4 4 0 0 0 6.5 15.5z" />
      <path d="M8 18.5 7 21M12.5 18.5l-1 2.5M17 18.5l-1 2.5" />
    </svg>
  );
}
function IconSnow() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" width="100%" height="100%">
      <path d="M6.5 14.5h10.8a3.7 3.7 0 0 0 .5-7.36 6 6 0 0 0-11.6-1.4A4 4 0 0 0 6.5 14.5z" />
      <path d="M9 18v3M9 18.5l-1.5 1M9 18.5l1.5 1M15 18v3M15 18.5l-1.5 1M15 18.5l1.5 1" />
    </svg>
  );
}
function IconStorm() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" width="100%" height="100%">
      <path d="M6.5 13.5h10.8a3.7 3.7 0 0 0 .5-7.36 6 6 0 0 0-11.6-1.4A4 4 0 0 0 6.5 13.5z" />
      <path d="M13 14.5 10 19h3l-2 4" />
    </svg>
  );
}
function IconDroplet() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" width="100%" height="100%">
      <path d="M12 2.5S5.5 10 5.5 14.5a6.5 6.5 0 0 0 13 0C18.5 10 12 2.5 12 2.5z" />
    </svg>
  );
}
function IconWind() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" width="100%" height="100%">
      <path d="M3 8h11a2.5 2.5 0 1 0-2.3-3.5" />
      <path d="M3 16h14a2.5 2.5 0 1 1-2.3 3.5" />
      <path d="M3 12h8" />
    </svg>
  );
}

function weatherIcon(code: number): { icon: ReactNode; label: string } {
  if (code === 0) return { icon: <IconSun />, label: "Açık" };
  if (code === 1 || code === 2) return { icon: <IconCloudSun />, label: "Az bulutlu" };
  if (code === 3) return { icon: <IconCloud />, label: "Bulutlu" };
  if (code === 45 || code === 48) return { icon: <IconFog />, label: "Sisli" };
  if ([51, 53, 55, 56, 57, 61, 63, 65, 66, 67, 80, 81, 82].includes(code)) return { icon: <IconRain />, label: "Yağmurlu" };
  if ([71, 73, 75, 77, 85, 86].includes(code)) return { icon: <IconSnow />, label: "Karlı" };
  if ([95, 96, 99].includes(code)) return { icon: <IconStorm />, label: "Fırtınalı" };
  return { icon: <IconCloud />, label: "Bulutlu" };
}

export default function HeaderClock() {
  const { current } = useProjects();
  const [now, setNow] = useState(() => new Date());
  const [weather, setWeather] = useState<Weather>(null);
  const ulke = current?.ulke ?? "";
  const il = current?.il ?? "";
  const ilce = current?.ilce ?? "";
  const enlem = current?.enlem;
  const boylam = current?.boylam;
  const location = current?.location?.trim() || "";
  const konumAdi = il ? konumMetni(ulke, il, ilce) : location;
  const anahtar = [ulke, il, ilce, enlem, boylam, il ? "" : location].join("|");

  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 1000);
    return () => clearInterval(id);
  }, []);

  useEffect(() => {
    // Proje değişince eski projenin havası ekranda kalmasın.
    setWeather(null);
    const cached = weatherCache.get(anahtar);
    if (cached && Date.now() - cached.at < CACHE_MS) {
      setWeather(cached.data);
      return;
    }
    let cancelled = false;
    (async () => {
      const geo = await projeNoktasi({ ulke, il, ilce, enlem, boylam, location });
      if (!geo || cancelled) return;
      const w = await fetchWeather(geo.lat, geo.lon);
      if (cancelled) return;
      weatherCache.set(anahtar, { data: w, at: Date.now() });
      setWeather(w);
    })();
    return () => {
      cancelled = true;
    };
    // anahtar, konumun tüm girdilerini içerir.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [anahtar]);

  const { date, shortDate, time } = fmt(now);
  const w = weather ? weatherIcon(weather.code) : null;

  return (
    // Kutunun içeriği ekran genişliğine değil, kutuya kalan yere göre
    // uyarlanır (container query): dar alanda kısa tarih, hava durumu gizli.
    <div
      data-testid="ust-saat"
      className="hidden md:flex flex-1 min-w-[112px] py-1.5 rounded-[10px] px-2 border"
      style={{ background: "rgba(255,255,255,.05)", borderColor: "var(--chrome-border)", containerType: "inline-size" }}
    >
    <div className="flex w-full items-center justify-center gap-4 whitespace-nowrap">
      {weather && w && (
        <>
          <div data-testid="ust-hava" className="hidden [@container(min-width:290px)]:flex items-center gap-2.5 shrink-0" title={`${konumAdi} · ${w.label}`}>
            <span style={{ color: "var(--group-accent)", width: 24, height: 24, display: "block" }}>{w.icon}</span>
            <div className="flex flex-col gap-0.5 leading-none">
              <div className="flex items-baseline gap-1.5">
                <span className="text-[19px] font-extrabold tabular-nums" style={{ color: "var(--group-accent)" }}>
                  {weather.tempC}°
                </span>
                <span className="text-[10.5px] font-medium" style={{ color: "var(--chrome-text-2)" }}>
                  {w.label}
                </span>
              </div>
              <div className="flex items-center gap-2.5 text-[10px]" style={{ color: "var(--chrome-text-3)" }}>
                <span className="flex items-center gap-1">
                  <span style={{ width: 10, height: 10, display: "block" }}><IconDroplet /></span>
                  {weather.humidity}%
                </span>
                <span className="flex items-center gap-1">
                  <span style={{ width: 10, height: 10, display: "block" }}><IconWind /></span>
                  {weather.windKmh} km/h
                </span>
              </div>
            </div>
          </div>
          <span className="hidden [@container(min-width:290px)]:block w-px self-stretch shrink-0" style={{ background: "var(--chrome-border)" }} />
        </>
      )}
      <div data-testid="ust-tarih" className="flex flex-col items-center gap-0.5 leading-none shrink-0">
        <span className="text-[10.5px] font-medium" style={{ color: "var(--chrome-text-2)" }}>
          <span className="[@container(min-width:160px)]:hidden">{shortDate}</span>
          <span className="hidden [@container(min-width:160px)]:inline">{date}</span>
        </span>
        <span
          className="text-[21px] font-bold tabular-nums"
          style={{
            color: "var(--group-accent)",
            letterSpacing: "-0.02em",
          }}
        >
          {time}
        </span>
      </div>
    </div>
    </div>
  );
}
