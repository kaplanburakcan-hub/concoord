import { Navigate } from "react-router-dom";
import { useProjects } from "../ProjectContext";

// "Proje Bilgileri" menüsü: aktif projenin detay (künye) ekranına yönlendirir.
export default function ProjeBilgileriYonlendir() {
  const { current, loading } = useProjects();
  if (loading) return <p className="text-beton-400">Yükleniyor…</p>;
  if (!current) return <p className="p-6 text-beton-400">Önce üst bardan bir proje seçin.</p>;
  return <Navigate to={`/projects/${current.id}`} replace />;
}
