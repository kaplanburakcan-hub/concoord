// Gider yeri seçimlerinde "direkt · disiplin" seçenekleri (değer: direkt:<disiplin>).
export default function DirektSecenekleri({ disiplinler }: { disiplinler: string[] }) {
  return (
    <optgroup label="Direkt giderler (imalat)">
      {disiplinler.map((d) => <option key={d} value={`direkt:${d}`}>Direkt · {d}</option>)}
    </optgroup>
  );
}
