// İş programı sayfası iki türle çalışır (idari / uygulama). Bu sarmalayıcı,
// /schedule isteklerine seçili türü ekler.
import { api as baseApi, apiUpload as baseUpload } from "../../api/client";

export type Program = "idari" | "uygulama";

let program: Program = "uygulama";
export function setProgram(p: Program) { program = p; }

function withProgram(path: string) {
  if (!path.includes("/schedule")) return path;
  return `${path}${path.includes("?") ? "&" : "?"}program=${program}`;
}

export function api<T = unknown>(path: string, opts?: Parameters<typeof baseApi>[1]) {
  return baseApi<T>(withProgram(path), opts);
}

export function apiUpload<T = unknown>(path: string, form: FormData) {
  return baseUpload<T>(withProgram(path), form);
}
