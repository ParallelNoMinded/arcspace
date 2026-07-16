import React, { useState } from "react";
import { FileCode, ArrowRight, Sparkles, Bot } from "lucide-react";

const PRESET_IDEAS = [
  {
    title: "RAG База знаний + GDPR",
    query:
      "Спроектируй корпоративный умный RAG-чатбот для работы с PDF. Обязательны следующие нормативы: семантический чанкинг для разделения, генерация векторов, гибридный векторный индекс pgvector с HNSW разметкой, обязательный аудит-лог SEC-OP-11 и семантическое кэширование для ускорения.",
  },
  {
    title: "FinTech API с защитой от DDoS",
    query:
      "Создай отказоустойчивую схему FinTech платежного шлюза. Необходим API Gateway с лимитированием rate-limiting (SEC-OP-02) для отражения DDoS, асимметричные RSA ключи для подписи токенов SEC-OP-01, защита от инъекций SEC-OP-03, и TLS 1.3 на шлюзе для шифрования.",
  },
  {
    title: "Enterprise Storage + Backup",
    query:
      "Разработай архитектуру корпоративного облачного хранилища. Нужна глубокая валидация загрузки файлов и антивирусное сканирование (SEC-OP-17), хранение конфигов в Vault-паттерне SEC-OP-07, mTLS шифрование трафика и резервный сценарий аварийного восстановления с GPG-бэкапами SEC-OP-18.",
  },
];

interface LandingProps {
  requirementsInput: string;
  onRequirementsChange: (value: string) => void;
  onAnalyze: (text: string) => void;
  onOpenAgent: () => void;
}

export function Landing({
  requirementsInput,
  onRequirementsChange,
  onAnalyze,
  onOpenAgent,
}: LandingProps) {
  const [dragActive, setDragActive] = useState(false);

  const handleDrag = (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (e.type === "dragenter" || e.type === "dragover") {
      setDragActive(true);
    } else if (e.type === "dragleave") {
      setDragActive(false);
    }
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setDragActive(false);

    if (e.dataTransfer.files && e.dataTransfer.files[0]) {
      const file = e.dataTransfer.files[0];
      const reader = new FileReader();
      reader.onload = (event) => {
        const text = event.target?.result as string;
        onRequirementsChange(text);
        onAnalyze(text);
      };
      reader.readAsText(file);
    }
  };

  const selectPreset = (text: string) => {
    onRequirementsChange(text);
    onAnalyze(text);
  };

  return (
    <div className="flex-1 flex flex-col items-center justify-center px-4 py-16 relative">
      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-96 h-96 bg-gradient-radial from-blue-600/15 via-cyan-900/5 to-transparent blur-[80px] rounded-full pointer-events-none"></div>

      <div className="w-full max-w-full z-10 text-center flex flex-col items-center gap-10 px-8 md:px-16">
        <div className="flex flex-col items-center gap-4 animate-fade-in">
          <div className="w-16 h-16 rounded-2xl bg-gradient-to-br from-cyan-400 via-blue-600 to-indigo-800 p-[1px] shadow-[0_0_30px_rgba(6,182,212,0.3)]">
            <div className="w-full h-full bg-page rounded-2xl flex items-center justify-center">
              <span className="text-transparent bg-clip-text bg-gradient-to-r from-cyan-400 to-blue-600 font-black text-2xl tracking-tighter">
                AS
              </span>
            </div>
          </div>
          <h1 className="text-4xl md:text-5xl font-bold tracking-tight text-heading font-sans mt-2">
            ARC<span className="text-cyan-400">SPACE</span>
          </h1>
          <p className="text-secondary text-sm md:text-base max-w-full mt-1 font-mono tracking-wide">
            ПРОСТРАНСТВО СИСТЕМНОГО АРХИТЕКТОРА
          </p>
          <div className="h-px w-24 bg-gradient-to-r from-transparent via-cyan-500/50 to-transparent"></div>
        </div>

        <div
          id="requirements_dropzone"
          className={`w-full bg-card/80 border-2 rounded-2xl p-6 md:p-8 transition-all duration-300 ${
            dragActive
              ? "border-cyan-400 bg-cyan-950/20 shadow-[0_0_30px_rgba(6,182,212,0.15)] scale-[1.01]"
              : "border-panel hover:border-subtle/80 hover:shadow-[0_0_20px_rgba(30,41,59,0.5)]"
          }`}
          onDragEnter={handleDrag}
          onDragOver={handleDrag}
          onDragLeave={handleDrag}
          onDrop={handleDrop}
        >
          <div className="flex flex-col gap-6">
            <div className="flex items-center justify-between text-left">
              <div className="flex items-center gap-3">
                <FileCode className="text-cyan-400 w-5 h-5 animate-pulse" />
                <div>
                  <h3 className="text-heading text-sm font-semibold">
                    Анализ ИИ-Архитектуры
                  </h3>
                  <p className="text-[11px] text-secondary mt-0.5">
                    Вставьте текст требований или перетащите файл specifications.md
                  </p>
                </div>
              </div>
              <button
                onClick={onOpenAgent}
                className="hidden sm:flex items-center gap-2 px-3 py-1.5 bg-cyan-950/50 border border-cyan-800/40 rounded text-[10px] text-cyan-400 font-mono hover:bg-cyan-900/50 hover:border-cyan-600 transition-colors cursor-pointer"
              >
                <Bot className="w-3 h-3" /> AI Agent
              </button>
            </div>

            <textarea
              id="requirements_textarea"
              value={requirementsInput}
              onChange={(e) => onRequirementsChange(e.target.value)}
              placeholder="Опишите вашу систему детально... Например: 'Нужна распределенная RAG-структура с семантическим чанкингом, защитой эндпоинтов по SEC-OP-01 и семантическим кэшем для оптимизации стоимости вызовов ИИ.'"
              className="w-full h-36 bg-input border border-panel/80 rounded-xl p-4 text-sm text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500/50 focus:ring-1 focus:ring-cyan-500/20 resize-none transition-all font-mono"
            />

            <div className="flex flex-col sm:flex-row justify-between items-center gap-4 pt-1">
              <div className="text-xs text-muted italic text-center sm:text-left flex items-center gap-2">
                <span className="inline-block w-1.5 h-1.5 rounded-full bg-cyan-400 animate-ping"></span>
                Перетащите сюда PRD проекта (requirements.md)
              </div>

              <button
                id="submit_requirements_btn"
                onClick={() => onAnalyze(requirementsInput)}
                className="w-full sm:w-auto px-6 py-3 bg-accent hover:opacity-80 text-white rounded-xl text-xs font-semibold tracking-wider uppercase shadow-lg transition-all flex items-center justify-center gap-2 group border border-accent/30 cursor-pointer"
              >
                Генерировать контур
                <ArrowRight className="w-4 h-4 transition-transform group-hover:translate-x-1" />
              </button>
            </div>
          </div>
        </div>

        <div className="w-full flex flex-col gap-3">
          <span className="text-[10px] text-muted tracking-widest font-mono uppercase text-center">
            ИЛИ ВЫБЕРИТЕ ПРОЕКТНЫЙ ШАБЛОН ДЛЯ ОЦЕНКИ:
          </span>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            {PRESET_IDEAS.map((preset, idx) => (
              <button
                key={idx}
                onClick={() => selectPreset(preset.query)}
                className="bg-card/50 border border-panel/60 rounded-xl p-4 text-left hover:bg-elevated/60 hover:border-cyan-900/40 transition-all group flex flex-col justify-between gap-2 text-xs"
              >
                <div className="flex items-center gap-2">
                  <Sparkles className="w-3.5 h-3.5 text-cyan-400 group-hover:rotate-12 transition-transform" />
                  <span className="text-primary font-semibold group-hover:text-cyan-300 transition-colors">
                    {preset.title}
                  </span>
                </div>
                <span className="text-[11px] text-muted line-clamp-2 mt-1 leading-relaxed">
                  {preset.query}
                </span>
              </button>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
