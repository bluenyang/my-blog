import java.io.ByteArrayOutputStream;
import java.io.OutputStream;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import net.sourceforge.plantuml.FileFormat;
import net.sourceforge.plantuml.FileFormatOption;
import net.sourceforge.plantuml.SourceStringReader;
import org.omg.sysml.interactive.SysMLInteractive;

/**
 * SysML v2 모델을 검증하고 그림을 만든다.
 *
 * <p>Model check &lt;model-dir&gt; | Model render &lt;model-dir&gt; &lt;out-dir&gt;
 *
 * <p>종료 코드: 0 정상, 1 모델이나 그림의 오류, 2 잘못된 사용법.
 */
public class Model {
  private static final String LIBRARY = "/opt/sysml/sysml.library";

  private static PrintStream out;

  public static void main(String[] args) throws Exception {
    out = System.out;
    // 커널이 라이브러리를 읽으며 표준 출력에 쓰는 로그를 버린다
    System.setOut(new PrintStream(OutputStream.nullOutputStream()));

    boolean render = args.length == 3 && args[0].equals("render");
    if (!render && !(args.length == 2 && args[0].equals("check"))) {
      out.println("usage: check <model-dir> | render <model-dir> <out-dir>");
      System.exit(2);
    }

    Path dir = Path.of(args[1]);
    SysMLInteractive kernel = SysMLInteractive.createInstance();
    kernel.loadLibrary(LIBRARY);

    boolean ok = load(kernel, dir);
    if (ok && render) {
      ok = renderAll(kernel, dir, Path.of(args[2]));
    }
    System.exit(ok ? 0 : 1);
  }

  /** order.txt의 순서대로 읽는다. 뒤의 파일은 앞의 파일만 참조할 수 있다. */
  private static boolean load(SysMLInteractive kernel, Path dir) throws Exception {
    boolean ok = true;
    for (String name : entries(dir.resolve("order.txt"))) {
      var result = kernel.process(Files.readString(dir.resolve(name)));
      if (result.getException() != null) {
        out.println(name + ": ERROR " + result.formatException());
        ok = false;
        continue;
      }
      for (var issue : result.getIssues()) {
        out.printf(
            "%s:%s:%s: %s %s%n",
            name, issue.getLineNumber(), issue.getColumn(), issue.getSeverity(), issue.getMessage());
      }
      ok &= !result.hasErrors();
    }
    return ok;
  }

  /** views.txt의 한 줄: 파일이름 보기종류 요소 (예: system INTERCONNECTION BlogSystem::system) */
  private static boolean renderAll(SysMLInteractive kernel, Path dir, Path target)
      throws Exception {
    boolean ok = true;
    for (String line : entries(dir.resolve("views.txt"))) {
      String[] view = line.split("\\s+");
      if (view.length != 3 || !view[0].matches("[a-z0-9-]+")) {
        out.println("views.txt: ERROR expected '<name> <VIEW> <element>': " + line);
        ok = false;
        continue;
      }
      var result = kernel.viz(List.of(view[2]), List.of(view[1]), List.of("PUMLCODE"), List.of());
      String source = result.getPlantUML();
      if (source == null) {
        source = result.getText();
      }
      if (result.hasException() || source == null || !source.contains("@startuml")) {
        out.println("views.txt: ERROR cannot render '" + line + "': " + result);
        ok = false;
        continue;
      }
      // 요소 ID는 실행마다 바뀌므로 지운다. 남겨 두면 그림을 만들 때마다 diff가 생긴다
      String svg = draw(source.replaceAll("\\[\\[psysml:[^\\]]*\\]\\]", ""));
      if (svg == null) {
        out.println("views.txt: ERROR PlantUML failed for '" + line + "'");
        ok = false;
        continue;
      }
      Files.writeString(target.resolve(view[0] + ".svg"), svg + "\n");
    }
    return ok;
  }

  /** 실패하면 null. PlantUML은 오류도 그림으로 그리므로 설명과 내용을 확인한다. */
  private static String draw(String source) throws Exception {
    var bytes = new ByteArrayOutputStream();
    var description =
        new SourceStringReader(source).outputImage(bytes, new FileFormatOption(FileFormat.SVG));
    String svg = bytes.toString(StandardCharsets.UTF_8);
    if (description == null
        || description.getDescription().contains("Error")
        || svg.contains("Graphviz has crashed")
        || svg.contains("Cannot find Graphviz")
        || svg.contains("An error has occured")) {
      return null;
    }
    // 원본과 실행 환경이 적힌 주석을 지운다
    return svg.replaceAll("(?s)<!--.*?-->", "").strip();
  }

  private static List<String> entries(Path file) throws Exception {
    return Files.readAllLines(file).stream()
        .map(String::strip)
        .filter(line -> !line.isEmpty() && !line.startsWith("#"))
        .toList();
  }
}
