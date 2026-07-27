# Пути к директориям относительно папки report/
DIAGRAMS_DIR = ../docs/diagrams
IMAGES_DIR = ../docs/images
REPORT_MD = report.md
OUTPUT_PDF = report.pdf
OUTPUT_HTML = report.html

# Автоматический поиск всех .d2 диаграмм в папке diagrams
DIAGRAM_SOURCES = $(wildcard $(DIAGRAMS_DIR)/*.d2)
SVG_FILES = $(patsubst $(DIAGRAMS_DIR)/%.d2, $(IMAGES_DIR)/%.svg, $(DIAGRAM_SOURCES))

.PHONY: all diagrams pdf html clean

all: diagrams pdf html

# Рендеринг всех диаграмм из .d2 в .svg с использованием ELK
diagrams: $(SVG_FILES)

$(IMAGES_DIR)/%.svg: $(DIAGRAMS_DIR)/%.d2
	@mkdir -p $(IMAGES_DIR)
	d2 --layout=elk $< $@

# Сборка финального PDF-отчета с использованием headless-браузера Chromium
pdf: $(OUTPUT_PDF)

$(OUTPUT_PDF): $(REPORT_MD) $(SVG_FILES) style.css
	# Создаем временный HTML-файл со стилями
	pandoc $(REPORT_MD) -s --css=style.css -o temp_report_pdf.html
	# Конвертируем HTML в PDF с помощью Chromium (корректный рендеринг SVG с foreignObject)
	chromium-browser --headless --no-sandbox --disable-gpu --print-to-pdf=$(OUTPUT_PDF) --no-pdf-header-footer temp_report_pdf.html
	@rm -f temp_report_pdf.html

# Сборка HTML-отчета со встроенными SVG и CSS для веб-портала
html: $(OUTPUT_HTML)

$(OUTPUT_HTML): $(REPORT_MD) $(SVG_FILES) style.css
	pandoc $(REPORT_MD) -s --self-contained --css=style.css -o $(OUTPUT_HTML)

clean:
	rm -f $(OUTPUT_PDF) $(OUTPUT_HTML) temp_report_pdf.html
	rm -rf $(IMAGES_DIR)