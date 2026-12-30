import java.io.ByteArrayOutputStream;
import java.io.OutputStream;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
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

  /**
   * order.txt의 순서대로 읽는다. 뒤의 파일은 앞의 파일만 참조할 수 있다.
   *
   * <p>틀린 파일에서 멈춘다. 계속 읽으면 그 파일을 참조하는 곳마다 오류가 번져 원인이 묻힌다.
   */
  private static boolean load(SysMLInteractive kernel, Path dir) throws Exception {
    for (String name : entries(dir.resolve("order.txt"))) {
      var result = kernel.process(Files.readString(dir.resolve(name)));
      if (result.getException() != null) {
        out.println(name + ": ERROR " + result.formatException());
        return false;
      }
      for (var issue : result.getIssues()) {
        out.printf(
            "%s:%s:%s: %s %s%n",
            name, issue.getLineNumber(), issue.getColumn(), issue.getSeverity(), issue.getMessage());
      }
      if (result.hasErrors()) {
        return false;
      }
    }
    return true;
  }

  /** views.txt의 한 줄: 파일이름 보기종류 요소 [스타일...] (예: system INTERCONNECTION BlogSystem::system LR) */
  private static boolean renderAll(SysMLInteractive kernel, Path dir, Path target)
      throws Exception {
    boolean ok = true;
    for (String line : entries(dir.resolve("views.txt"))) {
      String[] view = line.split("\\s+");
      if (view.length < 3 || !view[0].matches("[a-z0-9-]+")) {
        out.println("views.txt: ERROR expected '<name> <VIEW> <element> [STYLE...]': " + line);
        ok = false;
        continue;
      }
      List<String> styles = new ArrayList<>(Arrays.asList(view).subList(3, view.length));
      styles.add("PUMLCODE");
      var result = kernel.viz(List.of(view[2]), List.of(view[1]), styles, List.of());
      String source = result.getPlantUML();
      if (source == null) {
        source = result.getText();
      }
      if (result.hasException() || source == null || !source.contains("@startuml")) {
        out.println("views.txt: ERROR cannot render '" + line + "': " + result);
        ok = false;
        continue;
      }
      // 요소가 너무 많으면 일부를 빼고 그린 뒤 그림 안에 경고만 남긴다
      if (source.contains("EXCEEDS THE LIMIT")) {
        out.println("views.txt: ERROR too many elements, split the view: " + line);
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
    // 언어를 적지 않으면 Chrome이 한글 자모를 풀어서 그리는 글꼴을 고르기도 한다
    return svg.replaceAll("(?s)<!--.*?-->", "").replaceFirst("<svg ", "<svg lang=\"ko\" ").strip();
  }

  private static List<String> entries(Path file) throws Exception {
    return Files.readAllLines(file).stream()
        .map(String::strip)
        .filter(line -> !line.isEmpty() && !line.startsWith("#"))
        .toList();
  }
}
