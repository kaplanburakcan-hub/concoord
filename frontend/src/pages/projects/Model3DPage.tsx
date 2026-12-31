import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api, apiFetchBlob, apiUpload, RequestError } from "../../api/client";
import { useAuth } from "../../auth/AuthContext";

// 3B model — proje başına tek bir JSON paketi (görüntüleyicinin model/ dosyaları).
// Polimorfik documents motoru kullanılır (entity_type="project_3d_model");
// yeni tablo gerekmez. Paket, görüntüleyici (public/3d/viewer.html) açıldığında
// indirilir ve iframe'e postMessage ile verilir.
const ENTITY = "project_3d_model";
const CATEGORY = "Drawing";
const MAX_BYTES = 100 * 1024 * 1024;

type DocItem = { id: string; title: string; latest_version?: number };

export default function Model3DPage() {
  const { id = "" } = useParams();
  const { can } = useAuth();
  const canUpload = can("documents.upload");
  const canDelete = can("documents.delete");

  const [doc, setDoc] = useState<DocItem | null>(null);
  const [files, setFiles] = useState<Record<string, string> | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  // Mevcut model varken seçilen yeni dosya; onay kutusu işaretlenene kadar yüklenmez.
  const [bekleyen, setBekleyen] = useState<File | null>(null);
  const [onay, setOnay] = useState(false);
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setErr(null);
    try {
      const d = await api<{ documents: DocItem[] }>(
        `/projects/${id}/documents?entity_type=${ENTITY}&entity_id=${id}`, { projectId: id });
      const found = (d.documents ?? []).find((x) => x.latest_version);
      setDoc(found ?? null);
      if (found?.latest_version) {
        const url = await apiFetchBlob(`/projects/${id}/documents/${found.id}/versions/${found.latest_version}/download`);
        const text = await (await fetch(url)).text();
        URL.revokeObjectURL(url);
        setFiles(JSON.parse(text));
      } else {
        setFiles(null);
      }
    } catch (e) {
      setDoc(null);
      setFiles(null);
      setErr(e instanceof RequestError ? e.message : "3B model yüklenemedi.");
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => { load(); }, [load]);

  async function sil(docId: string) {
    await api(`/projects/${id}/documents/${docId}`, { method: "DELETE", projectId: id });
  }

  // Yeni modeli oluşturur. Mevcut model varsa önce silinir (çağıran onay almış olmalı).
  async function yeniModelYukle(file: File, mevcut: DocItem | null) {
    setBusy(true);
    setErr(null);
    try {
      if (mevcut) await sil(mevcut.id);
      const created = await api<{ document: { id: string } }>(`/projects/${id}/documents`, {
        method: "POST", projectId: id,
        body: { title: "3B Model", doc_category: CATEGORY, entity_type: ENTITY, entity_id: id },
      });
      const fd = new FormData();
      fd.append("file", file);
      await apiUpload(`/projects/${id}/documents/${created.document.id}/versions`, fd);
      setBekleyen(null);
      setOnay(false);
      await load();
    } catch (e) {
      setErr(e instanceof RequestError ? e.message : "Model yüklenemedi.");
    } finally {
      setBusy(false);
      if (fileRef.current) fileRef.current.value = "";
    }
  }

  function dosyaSecildi(file: File | undefined) {
    if (!file) return;
    if (!file.name.toLowerCase().endsWith(".json")) { setErr("3B model paketi .json uzantılı olmalıdır."); return; }
    if (file.size > MAX_BYTES) { setErr("Dosya 100 MB sınırını aşıyor."); return; }
    setErr(null);
    if (doc) {
      // Mevcut model var: kullanıcı onay kutusunu işaretleyene kadar bekle.
      setBekleyen(file);
      setOnay(false);
    } else {
      yeniModelYukle(file, null);
    }
  }

  async function modeliSil() {
    if (!doc || !window.confirm("3B model silinsin mi? Bu işlem geri alınamaz.")) return;
    setBusy(true);
    setErr(null);
    try {
      await sil(doc.id);
      await load();
    } catch (e) {
      setErr(e instanceof RequestError ? e.message : "Model silinemedi.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3 flex-wrap">
        <div>
          <Link to={`/projects/${id}`} className="text-xs text-beton-400 hover:text-beton-200">← Proje Bilgileri</Link>
          <h1 className="font-display text-xl font-bold text-beton-100">3B Model</h1>
        </div>
        <div className="flex items-center gap-2">
          {canDelete && doc && (
            <button type="button" onClick={modeliSil} disabled={busy}
              className="rounded-md border border-red-500/40 px-3 py-1.5 text-sm text-red-400 hover:bg-red-500/10 disabled:opacity-50">
              Model sil
            </button>
          )}
          {canUpload && (
            <>
              <input ref={fileRef} type="file" accept=".json,application/json" className="hidden"
                onChange={(e) => dosyaSecildi(e.target.files?.[0])} />
              <button type="button" onClick={() => fileRef.current?.click()} disabled={busy}
                className="rounded-md border border-beton-800 px-3 py-1.5 text-sm text-beton-200 hover:border-emniyet-500 disabled:opacity-50">
                {busy ? "İşleniyor…" : "Model ekle"}
              </button>
            </>
          )}
        </div>
      </div>

      {bekleyen && doc && (
        <div className="rounded-lg border border-red-500/40 p-3 text-sm text-beton-200 space-y-3">
          <label className="flex items-start gap-2 text-xs">
            <input type="checkbox" checked={onay} onChange={(e) => setOnay(e.target.checked)} className="mt-0.5" />
            <span>
              Mevcut 3B model silinip yerine "{bekleyen.name}" yüklensin. Önceki model geri alınamaz.
            </span>
          </label>
          <div className="flex justify-end gap-2">
            <button type="button" onClick={() => { setBekleyen(null); setOnay(false); if (fileRef.current) fileRef.current.value = ""; }}
              disabled={busy}
              className="rounded-md border border-beton-800 px-3 py-1.5 text-xs text-beton-300 hover:bg-beton-800 disabled:opacity-50">
              Vazgeç
            </button>
            <button type="button" onClick={() => yeniModelYukle(bekleyen, doc)} disabled={!onay || busy}
              className="rounded-md bg-red-600 px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-40">
              Önceki modeli sil ve yükle
            </button>
          </div>
        </div>
      )}

      {err && <p className="text-sm text-red-400">{err}</p>}

      {loading ? (
        <p className="text-beton-400 text-sm">Model yükleniyor…</p>
      ) : files ? (
        <iframe
          key={doc?.id + ":" + doc?.latest_version}
          ref={iframeRef}
          src={files["model/pos.txt"] !== undefined ? "/3d/viewer-aselsan.html" : "/3d/viewer.html"}
          title="3B Model görüntüleyici"
          className="w-full rounded-lg border border-beton-800 bg-beton-950"
          style={{ height: "calc(100vh - 220px)", minHeight: 520 }}
          onLoad={() => iframeRef.current?.contentWindow?.postMessage({ type: "kars-bundle", files }, window.location.origin)}
        />
      ) : (
        <div className="rounded-lg border border-beton-800 bg-beton-950 px-4 py-10 text-center text-sm text-beton-400">
          Bu proje için henüz 3B model yüklenmedi.
          {canUpload && <> "Model ekle" ile model paketini (.json) ekleyin.</>}
        </div>
      )}
    </div>
  );
}
