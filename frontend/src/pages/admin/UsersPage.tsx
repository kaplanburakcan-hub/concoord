import type { ReactNode } from "react";
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api, RequestError } from "../../api/client";
import type { User } from "../../api/client";

type UserRow = User & { row_version: number; created_at: string };

export default function UsersPage() {
  const [users, setUsers] = useState<UserRow[]>([]);
  const [q, setQ] = useState("");
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [showNew, setShowNew] = useState(false);

  async function load() {
    setLoading(true);
    setErr(null);
    try {
      const res = await api<{ users: UserRow[] }>(`/admin/users${q ? `?query=${encodeURIComponent(q)}` : ""}`);
      setUsers(res.users);
    } catch {
      setErr("Kullanıcılar yüklenemedi.");
    } finally {
      setLoading(false);
    }
  }
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function toggleActive(u: UserRow) {
    await api(`/admin/users/${u.id}`, {
      method: "PATCH",
      body: { is_active: !u.is_active, row_version: u.row_version },
    });
    load();
  }

  return (
    <div>
      <div className="flex items-center gap-3">
        <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Kullanıcılar</h1>
        <button
          onClick={() => setShowNew((v) => !v)}
          className="ml-auto rounded-md bg-emniyet-500 hover:bg-emniyet-600 text-white-solid font-semibold px-3 py-1.5 text-sm transition"
        >
          {showNew ? "Kapat" : "+ Yeni kullanıcı"}
        </button>
      </div>

      {showNew && <NewUserForm onCreated={() => { setShowNew(false); load(); }} />}

      <div className="mt-4 flex gap-2">
        <input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && load()}
          placeholder="Ara: e-posta, kullanıcı adı, ad"
          className="w-72 rounded-md bg-beton-900 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500"
        />
        <button onClick={load} className="rounded-md border border-beton-800 px-3 py-1.5 text-sm text-beton-200 hover:border-emniyet-500">
          Ara
        </button>
      </div>

      {err && <p className="mt-3 text-sm text-red-400">{err}</p>}

      <div className="mt-4 border border-beton-800 rounded-lg overflow-hidden">
        <table className="w-full text-sm">
          <thead className="bg-beton-900 text-beton-400">
            <tr>
              <Th>Ad</Th>
              <Th>E-posta</Th>
              <Th>Kullanıcı adı</Th>
              <Th>Görev</Th>
              <Th>Durum</Th>
              <Th>İzinler</Th>
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr><td colSpan={6} className="px-4 py-6 text-center text-beton-400">Yükleniyor…</td></tr>
            ) : users.length === 0 ? (
              <tr><td colSpan={6} className="px-4 py-6 text-center text-beton-400">Kayıt yok.</td></tr>
            ) : (
              users.map((u) => (
                <tr key={u.id} className="border-t border-beton-800">
                  <Td className="text-beton-200">{u.full_name}</Td>
                  <Td>{u.email}</Td>
                  <Td className="font-mono text-xs">{u.username}</Td>
                  <Td><TitleCell user={u} onSaved={load} /></Td>
                  <Td>
                    <div className="flex items-center gap-3 whitespace-nowrap">
                      <span
                        className={
                          "font-mono text-xs px-2 py-0.5 rounded " +
                          (u.is_active ? "bg-emniyet-500/15 text-emniyet-500" : "bg-beton-800 text-beton-400")
                        }
                      >
                        {u.is_active ? "aktif" : "pasif"}
                      </span>
                      <button
                        onClick={() => toggleActive(u)}
                        className="text-xs text-emniyet-400 hover:text-emniyet-300"
                      >
                        {u.is_active ? "Pasife al" : "Aktife al"}
                      </button>
                      <ProjectMembershipCell user={u} />
                      <PasswordCell user={u} />
                      <DeleteCell user={u} onDeleted={load} />
                    </div>
                  </Td>
                  <Td>
                    <Link to={`/admin/permissions?user=${u.id}`} className="text-emniyet-500 hover:underline">
                      matris →
                    </Link>
                  </Td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function NewUserForm({ onCreated }: { onCreated: () => void }) {
  const [f, setF] = useState({ full_name: "", email: "", username: "", title: "", password: "" });
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit() {
    setErr(null);
    setBusy(true);
    try {
      await api("/admin/users", { method: "POST", body: f });
      onCreated();
    } catch (e: unknown) {
      setErr("Oluşturulamadı — alanları ve benzersizliği kontrol edin.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mt-4 rounded-lg border border-beton-800 bg-beton-900 p-4 grid gap-3 sm:grid-cols-2">
      {(["full_name", "email", "username", "title", "password"] as const).map((k) => (
        <div key={k}>
          <label className="block text-xs text-beton-400 mb-1">
            {{ full_name: "Ad Soyad", email: "E-posta", username: "Kullanıcı adı", title: "Görev", password: "Parola (≥8)" }[k]}
          </label>
          <input
            type={k === "password" ? "password" : "text"}
            value={f[k]}
            onChange={(e) => setF({ ...f, [k]: e.target.value })}
            className="w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500"
          />
        </div>
      ))}
      {err && <p className="sm:col-span-2 text-sm text-red-400">{err}</p>}
      <div className="sm:col-span-2">
        <button
          onClick={submit}
          disabled={busy}
          className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 disabled:opacity-60 text-white-solid font-semibold px-4 py-1.5 text-sm transition"
        >
          {busy ? "Kaydediliyor…" : "Oluştur"}
        </button>
      </div>
    </div>
  );
}

// Görev (ünvan) — Admin bu alanı burada düzenler; proje üyeliğinden gelmez.
function TitleCell({ user, onSaved }: { user: UserRow; onSaved: () => void }) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(user.title ?? "");
  const [busy, setBusy] = useState(false);

  async function save() {
    setBusy(true);
    try {
      await api(`/admin/users/${user.id}`, {
        method: "PATCH",
        body: { title: value, row_version: user.row_version },
      });
      setEditing(false);
      onSaved();
    } finally {
      setBusy(false);
    }
  }

  if (!editing) {
    return (
      <span className="inline-flex items-center gap-3">
        <span className="text-beton-300">{user.title || <span className="text-beton-600">—</span>}</span>
        <button onClick={() => { setValue(user.title ?? ""); setEditing(true); }}
          className="text-xs text-emniyet-400 hover:text-emniyet-300">Düzenle</button>
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-2">
      <input
        value={value}
        onChange={(e) => setValue(e.target.value)}
        className="w-44 rounded-md bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-200 outline-none focus:border-emniyet-500"
      />
      <button onClick={save} disabled={busy}
        className="text-xs text-emniyet-400 hover:text-emniyet-300 disabled:opacity-60">Kaydet</button>
      <button onClick={() => setEditing(false)} className="text-xs text-beton-500 hover:text-beton-300">İptal</button>
    </span>
  );
}

function Th({ children }: { children: ReactNode }) {
  return <th className="text-left font-medium px-4 py-2">{children}</th>;
}
function Td({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <td className={"px-4 py-2 " + className}>{children}</td>;
}

type ProjeOzet = { id: string; code: string; name: string };
type RolOzet = { id: string; code: string; name: string };
type UyelikSatiri = { project: ProjeOzet; role_code: string; role_name: string };

// Kullanıcının proje üyeliklerini (proje + rol) gösterir, ekler ve çıkarır.
// Yetki (izin matrisi) bu üyeliğe bağlı çalışır: üye olmayan kullanıcı projeyi açamaz.
function ProjectMembershipCell({ user }: { user: UserRow }) {
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  const [projects, setProjects] = useState<ProjeOzet[]>([]);
  const [roles, setRoles] = useState<RolOzet[]>([]);
  const [rows, setRows] = useState<UyelikSatiri[]>([]);
  const [addPid, setAddPid] = useState("");
  const [addRole, setAddRole] = useState("");

  async function load() {
    setLoading(true);
    setMsg(null);
    try {
      const [pr, rr] = await Promise.all([
        api<{ projects: ProjeOzet[] }>("/projects"),
        api<{ roles: RolOzet[] }>("/admin/roles"),
      ]);
      setProjects(pr.projects);
      setRoles(rr.roles);
      setAddRole((cur) => cur || rr.roles[0]?.code || "");
      const lists = await Promise.all(
        pr.projects.map((p) =>
          api<{ members: { user_id: string; role_code: string; role_name: string }[] }>(
            `/admin/projects/${p.id}/members`
          )
            .then((r) =>
              r.members
                .filter((m) => m.user_id === user.id)
                .map((m) => ({ project: p, role_code: m.role_code, role_name: m.role_name }))
            )
            .catch(() => [] as UyelikSatiri[])
        )
      );
      setRows(lists.flat());
    } catch {
      setMsg("Projeler yüklenemedi.");
    } finally {
      setLoading(false);
    }
  }

  function toggle() {
    const next = !open;
    setOpen(next);
    if (next) load();
  }

  async function add() {
    if (!addPid || !addRole) return setMsg("Proje ve rol seçin.");
    setBusy(true);
    setMsg(null);
    try {
      await api(`/admin/projects/${addPid}/members`, {
        method: "POST",
        body: { user_id: user.id, role_code: addRole },
      });
      setAddPid("");
      await load();
    } catch (e) {
      setMsg(e instanceof RequestError ? e.message : "Eklenemedi.");
    } finally {
      setBusy(false);
    }
  }

  async function remove(pid: string) {
    if (!window.confirm(`${user.full_name} bu projeden çıkarılsın mı?`)) return;
    setBusy(true);
    setMsg(null);
    try {
      await api(`/admin/projects/${pid}/members/${user.id}`, { method: "DELETE" });
      await load();
    } catch (e) {
      setMsg(e instanceof RequestError ? e.message : "Çıkarılamadı.");
    } finally {
      setBusy(false);
    }
  }

  const eklenebilir = projects.filter((p) => !rows.some((r) => r.project.id === p.id));
  const selCls = "rounded bg-beton-950 border border-beton-800 px-2 py-1 text-xs text-beton-200 outline-none focus:border-emniyet-500";

  return (
    <span className="inline-flex flex-col whitespace-normal">
      <button onClick={toggle} className="text-xs text-emniyet-400 hover:text-emniyet-300 text-left">
        {open ? "Projeleri gizle" : "Projeler"}
      </button>
      {open && (
        <div className="mt-1 flex flex-col gap-1.5 rounded-md border border-beton-800 bg-beton-900 p-2 min-w-[16rem]">
          {loading && <span className="text-[11px] text-beton-500">Yükleniyor…</span>}
          {!loading && rows.length === 0 && (
            <span className="text-[11px] text-beton-500">Hiçbir projeye üye değil.</span>
          )}
          {rows.map((r) => (
            <div key={r.project.id} className="flex items-center justify-between gap-2 text-xs text-beton-200">
              <span>
                {r.project.name} <span className="text-beton-500">· {r.role_name}</span>
              </span>
              <button
                onClick={() => remove(r.project.id)}
                disabled={busy}
                className="text-red-400 hover:text-red-300 disabled:opacity-50"
              >
                Çıkar
              </button>
            </div>
          ))}
          {eklenebilir.length > 0 && roles.length > 0 && (
            <div className="flex flex-col gap-1 border-t border-beton-800 pt-1.5">
              <select value={addPid} onChange={(e) => setAddPid(e.target.value)} className={selCls}>
                <option value="">Proje seçin…</option>
                {eklenebilir.map((p) => (
                  <option key={p.id} value={p.id}>{p.name}</option>
                ))}
              </select>
              <select value={addRole} onChange={(e) => setAddRole(e.target.value)} className={selCls}>
                {roles.map((r) => (
                  <option key={r.id} value={r.code}>{r.name}</option>
                ))}
              </select>
              <button
                onClick={add}
                disabled={busy || !addPid}
                className="rounded bg-emniyet-500 hover:bg-emniyet-600 text-white-solid text-xs font-semibold px-2 py-1 disabled:opacity-50"
              >
                {busy ? "Ekleniyor…" : "Projeye ekle"}
              </button>
            </div>
          )}
          {msg && <span className="text-[11px] text-red-400">{msg}</span>}
        </div>
      )}
    </span>
  );
}

// Yönetici, kullanıcının parolasını doğrudan belirler (en az 8 karakter).
function PasswordCell({ user }: { user: UserRow }) {
  const [editing, setEditing] = useState(false);
  const [pw, setPw] = useState("");
  const [pw2, setPw2] = useState("");
  const [msg, setMsg] = useState<string | null>(null);
  const [ok, setOk] = useState(false);
  const [busy, setBusy] = useState(false);

  function close() {
    setEditing(false);
    setPw("");
    setPw2("");
    setMsg(null);
  }

  async function save() {
    if (pw.length < 8) return setMsg("Parola en az 8 karakter olmalı.");
    if (pw !== pw2) return setMsg("Parolalar eşleşmiyor.");
    setBusy(true);
    setMsg(null);
    try {
      await api(`/admin/users/${user.id}/password`, { method: "PUT", body: { password: pw } });
      setOk(true);
      setMsg(`Parola güncellendi. ${user.full_name} için açık oturumlar kapatıldı.`);
      setPw("");
      setPw2("");
      setEditing(false);
    } catch {
      setOk(false);
      setMsg("Parola güncellenemedi.");
    } finally {
      setBusy(false);
    }
  }

  if (!editing) {
    return (
      <span className="inline-flex flex-col">
        <button
          onClick={() => { setOk(false); setMsg(null); setEditing(true); }}
          className="text-xs text-emniyet-400 hover:text-emniyet-300"
        >
          Şifre belirle
        </button>
        {msg && <span className={`text-[11px] ${ok ? "text-emniyet-400" : "text-red-400"}`}>{msg}</span>}
      </span>
    );
  }

  return (
    <div className="flex flex-col gap-1.5 rounded-md border border-beton-800 bg-beton-900 p-2">
      <input
        type="password"
        placeholder="Yeni parola (≥8)"
        value={pw}
        onChange={(e) => setPw(e.target.value)}
        className="rounded bg-beton-950 border border-beton-800 px-2 py-1 text-xs text-beton-200 outline-none focus:border-emniyet-500"
      />
      <input
        type="password"
        placeholder="Parola tekrar"
        value={pw2}
        onChange={(e) => setPw2(e.target.value)}
        className="rounded bg-beton-950 border border-beton-800 px-2 py-1 text-xs text-beton-200 outline-none focus:border-emniyet-500"
      />
      {msg && <span className="text-[11px] text-red-400">{msg}</span>}
      <div className="flex gap-2">
        <button
          onClick={save}
          disabled={busy}
          className="rounded bg-emniyet-500 hover:bg-emniyet-600 text-white-solid text-xs font-semibold px-2 py-1 disabled:opacity-50"
        >
          {busy ? "Kaydediliyor…" : "Kaydet"}
        </button>
        <button onClick={close} className="text-xs text-beton-500 hover:text-beton-300">İptal</button>
      </div>
    </div>
  );
}

// Kullanıcıyı kalıcı olarak siler. Kaydı olan kullanıcılar sunucuda reddedilir.
function DeleteCell({ user, onDeleted }: { user: UserRow; onDeleted: () => void }) {
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  async function remove() {
    if (!window.confirm(`${user.full_name} (${user.username}) kalıcı olarak silinecek. Bu işlem geri alınamaz. Devam edilsin mi?`)) return;
    setBusy(true);
    setMsg(null);
    try {
      await api(`/admin/users/${user.id}`, { method: "DELETE" });
      onDeleted();
    } catch (e) {
      setMsg(e instanceof RequestError ? e.message : "Silinemedi.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <span className="inline-flex flex-col">
      <button
        onClick={remove}
        disabled={busy}
        className="text-xs text-red-400 hover:text-red-300 disabled:opacity-50"
      >
        {busy ? "Siliniyor…" : "Sil"}
      </button>
      {msg && <span className="text-[11px] text-red-400 max-w-[18rem]">{msg}</span>}
    </span>
  );
}
