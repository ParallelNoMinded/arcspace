#!/usr/bin/env sh
# Рендерит исходники PlantUML diagrams/*.puml в docs/images/*.svg.
# Тот же цикл выполняется в CI; локально нужны Java и PlantUML JAR
# (задайте PLANTUML_JAR, если он не лежит в /plantuml.jar).
set -eu
cd "$(dirname "$0")/.."
mkdir -p docs/images
for file in diagrams/*.puml; do
  name=$(basename "$file" .puml)
  echo "plantuml: $file -> docs/images/$name.svg"
  java -jar "${PLANTUML_JAR:-/plantuml.jar}" -tsvg -o "../docs/images" "$file"
done
