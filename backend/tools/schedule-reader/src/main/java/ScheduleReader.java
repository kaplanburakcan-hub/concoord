import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.File;
import java.io.InputStream;
import java.nio.ByteBuffer;
import java.nio.charset.CharacterCodingException;
import java.nio.charset.Charset;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.io.PrintStream;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import org.mpxj.*;
import org.mpxj.primavera.PrimaveraXERFileReader;
import org.mpxj.reader.UniversalProjectReader;

/**
 * .mpp / .xer / .xml iş programını okuyup stdout'a JSON yazar.
 * Kullanım: java ScheduleReader <dosya>
 * Dosyada dolu olan TÜM görev alanları (özel alanlar dahil) "values" içinde döner.
 */
public class ScheduleReader {
    public static void main(String[] args) throws Exception {
        PrintStream out = new PrintStream(System.out, true, "UTF-8");
        // Kütüphanelerin stdout'a yazdıkları JSON'u bozmasın.
        System.setOut(System.err);
        List<ProjectFile> all = open(new File(args[0]));
        ProjectFile project = null;
        for (ProjectFile p : all) {
            if (project == null || p.getTasks().size() > project.getTasks().size()) project = p;
        }
        if (project == null || project.getTasks().isEmpty()) {
            System.err.println("NO_SCHEDULE");
            System.exit(3);
        }
        out.println(new ObjectMapper().writeValueAsString(read(project, all.size())));
    }

    /** XER kodlama belirtmez: geçerli UTF-8 değilse Türkçe Windows (1254) varsayılır. */
    static List<ProjectFile> open(File file) throws Exception {
        if (!file.getName().toLowerCase(Locale.ROOT).endsWith(".xer")) {
            return new UniversalProjectReader().readAll(file);
        }
        Charset charset = StandardCharsets.UTF_8;
        try {
            charset.newDecoder().decode(ByteBuffer.wrap(Files.readAllBytes(file.toPath())));
        } catch (CharacterCodingException e) {
            charset = Charset.forName("windows-1254");
        }
        PrimaveraXERFileReader reader = new PrimaveraXERFileReader();
        reader.setCharset(charset);
        try (InputStream in = Files.newInputStream(file.toPath())) {
            return reader.readAll(in);
        }
    }

    static Map<String, Object> read(ProjectFile project, int projectCount) {
        ProjectProperties props = project.getProjectProperties();
        List<String> warnings = new ArrayList<>();
        if (projectCount > 1) {
            warnings.add("Dosyada " + projectCount + " proje var; en çok faaliyeti olan alındı.");
        }

        // Sütunlar: dosyada dolu olan alanlar.
        Map<FieldType, Map<String, Object>> columns = new LinkedHashMap<>();
        Set<FieldType> populated = project.getTasks().getPopulatedFields();
        Map<String, Integer> keys = new LinkedHashMap<>();
        for (FieldType f : populated) {
            String type = typeOf(f);
            if (type == null || "NAME".equals(f.name()) || "SUMMARY".equals(f.name())) continue;
            String key = f.name();
            int n = keys.merge(key, 1, Integer::sum);
            if (n > 1) key = key + "_" + n;
            String label = f.getName();
            CustomField custom = project.getCustomFields().get(f);
            if (custom != null && custom.getAlias() != null && !custom.getAlias().isBlank()) {
                label = custom.getAlias();
            }
            Map<String, Object> col = new LinkedHashMap<>();
            col.put("key", key);
            col.put("label", label);
            col.put("type", type);
            columns.put(f, col);
        }
        Map<String, Map<String, Object>> codeColumns = new LinkedHashMap<>();
        Set<String> used = new java.util.HashSet<>();

        List<Map<String, Object>> tasks = new ArrayList<>();
        List<Map<String, Object>> relations = new ArrayList<>();
        for (Task t : project.getTasks()) {
            if (t.getNull() || isProjectSummary(t)) continue;
            Map<String, Object> m = new LinkedHashMap<>();
            m.put("uid", t.getUniqueID());
            Task parent = t.getParentTask();
            m.put("parent", parent == null || isProjectSummary(parent) ? null : parent.getUniqueID());
            boolean summary = t.getSummary() || !t.getChildTasks().isEmpty();
            String code = !summary && t.getActivityID() != null ? t.getActivityID() : t.getWBS();
            if (code == null || code.isBlank()) code = t.getOutlineNumber();
            m.put("code", code);
            m.put("name", t.getName());
            m.put("summary", summary);
            m.put("milestone", t.getMilestone());
            m.put("start", date(t.getStart()));
            m.put("finish", date(t.getFinish()));
            m.put("baseline_start", date(t.getBaselineStart()));
            m.put("baseline_finish", date(t.getBaselineFinish()));
            m.put("actual_start", date(t.getActualStart()));
            m.put("actual_finish", date(t.getActualFinish()));
            m.put("duration_days", days(t.getDuration(), props));
            m.put("percent", number(t.getPercentageComplete()));
            m.put("cost", number(t.getCost()));
            m.put("work_hours", hours(t.getWork(), props));

            Map<String, Object> values = new LinkedHashMap<>();
            for (Map.Entry<FieldType, Map<String, Object>> e : columns.entrySet()) {
                Object v = convert(t.getCachedValue(e.getKey()), e.getKey(), props);
                if (v == null) continue;
                String key = (String) e.getValue().get("key");
                values.put(key, v);
                if (meaningful(v)) used.add(key);
            }
            for (Map.Entry<ActivityCode, ActivityCodeValue> e : t.getActivityCodeValues().entrySet()) {
                String key = "code:" + e.getKey().getName();
                codeColumns.computeIfAbsent(key, k -> column(k, e.getKey().getName(), "text"));
                ActivityCodeValue v = e.getValue();
                String text = v.getDescription() == null || v.getDescription().isBlank()
                    ? v.getName() : v.getName() + " - " + v.getDescription();
                values.put(key, text);
                used.add(key);
            }
            m.put("values", values);

            List<Map<String, Object>> assignments = new ArrayList<>();
            for (ResourceAssignment a : t.getResourceAssignments()) {
                Resource r = a.getResource();
                if (r == null) continue;
                Map<String, Object> am = new LinkedHashMap<>();
                am.put("resource", r.getName());
                am.put("type", r.getType() == null ? null : r.getType().name());
                am.put("units", number(a.getUnits()));
                am.put("work_hours", hours(a.getWork(), props));
                am.put("actual_work_hours", hours(a.getActualWork(), props));
                am.put("cost", number(a.getCost()));
                assignments.add(am);
            }
            m.put("assignments", assignments);
            tasks.add(m);

            for (Relation rel : t.getPredecessors()) {
                Task pred = rel.getPredecessorTask();
                if (pred == null) continue;
                Map<String, Object> r = new LinkedHashMap<>();
                r.put("pred", pred.getUniqueID());
                r.put("succ", t.getUniqueID());
                r.put("type", type(rel.getType()));
                r.put("lag_days", lagDays(rel.getLag(), pred, props));
                relations.add(r);
            }
        }

        List<Map<String, Object>> cols = new ArrayList<>();
        for (Map<String, Object> c : columns.values()) {
            if (used.contains((String) c.get("key"))) cols.add(c);
        }
        cols.addAll(codeColumns.values());

        Map<String, Object> result = new LinkedHashMap<>();
        result.put("name", props.getProjectTitle() != null ? props.getProjectTitle() : props.getName());
        result.put("currency", props.getCurrencyCode());
        result.put("columns", cols);
        result.put("tasks", tasks);
        result.put("relations", relations);
        result.put("warnings", warnings);
        return result;
    }

    static boolean isProjectSummary(Task t) {
        return t.getUniqueID() != null && t.getUniqueID() == 0
            && (t.getOutlineLevel() == null || t.getOutlineLevel() == 0);
    }

    static Map<String, Object> column(String key, String label, String type) {
        Map<String, Object> c = new LinkedHashMap<>();
        c.put("key", key);
        c.put("label", label);
        c.put("type", type);
        return c;
    }

    /** Arayüzün biçimlendirme türü; null → sütun olarak gösterilmez. */
    static String typeOf(FieldType f) {
        DataType d = f.getDataType();
        if (d == null) return null;
        switch (d) {
            case STRING: case NOTES: return "text";
            case DATE: return "date";
            case DURATION: case DELAY: return "duration";
            case WORK: return "hours";
            case CURRENCY: return "money";
            case NUMERIC: case INTEGER: case SHORT: case PERCENTAGE: case UNITS: return "number";
            case BOOLEAN: return "bool";
            // Kimlik, ikili veri ve liste türleri sütun olmaz (bağlantı ve atamalar ayrı taşınır).
            case GUID: case BINARY: case RELATION_LIST: case MAP: case DATE_RANGE_LIST: case SUBPROJECT:
            case ACTIVITY_CODE_LIST: case ACTIVITY_CODE_VALUES: case CODE_VALUES: case EXPENSE_ITEM_LIST:
            case STEP_LIST: case TIMEPHASED_WORK_LIST: case TIMEPHASED_COST_LIST: return null;
            default: return "text";
        }
    }

    static Object convert(Object v, FieldType f, ProjectProperties props) {
        if (v == null) return null;
        String type = typeOf(f);
        if (v instanceof Duration) {
            return "hours".equals(type) ? hours((Duration) v, props) : days((Duration) v, props);
        }
        if (v instanceof LocalDateTime) return date((LocalDateTime) v);
        if (v instanceof Boolean) return v;
        if (v instanceof Number) return number((Number) v);
        String s = v.toString().trim();
        if (s.isEmpty()) return null;
        return s.length() > 2000 ? s.substring(0, 2000) : s;
    }

    static boolean meaningful(Object v) {
        if (v instanceof Boolean) return (Boolean) v;
        if (v instanceof Number) return ((Number) v).doubleValue() != 0;
        return true;
    }

    static String date(LocalDateTime d) {
        return d == null ? null : d.toLocalDate().toString();
    }

    static Double number(Number n) {
        if (n == null) return null;
        double d = n.doubleValue();
        return Double.isFinite(d) ? Math.round(d * 10000) / 10000.0 : null;
    }

    static Double days(Duration d, ProjectProperties props) {
        return d == null ? null : number(d.convertUnits(TimeUnit.DAYS, props).getDuration());
    }

    static Double hours(Duration d, ProjectProperties props) {
        return d == null ? null : number(d.convertUnits(TimeUnit.HOURS, props).getDuration());
    }

    static double lagDays(Duration lag, Task pred, ProjectProperties props) {
        if (lag == null || lag.getDuration() == 0) return 0;
        if (lag.getUnits() == TimeUnit.PERCENT || lag.getUnits() == TimeUnit.ELAPSED_PERCENT) {
            Double base = days(pred.getDuration(), props);
            return base == null ? 0 : base * lag.getDuration() / 100;
        }
        Double d = days(lag, props);
        return d == null ? 0 : d;
    }

    static String type(RelationType t) {
        if (t == null) return "FS";
        switch (t) {
            case START_START: return "SS";
            case FINISH_FINISH: return "FF";
            case START_FINISH: return "SF";
            default: return "FS";
        }
    }
}
