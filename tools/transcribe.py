"""Local speech recognition. Accept a model directory, video path and language."""
import os
import sys
import platform
from pathlib import Path

model, video, lang = sys.argv[1:]
if not Path(model).is_dir():
    raise ValueError("Local model path required")
lang = None if lang in ("", "auto") else lang
os.environ["HF_HUB_OFFLINE"] = "1"
sys.stdout.reconfigure(encoding="utf-8")
def emit(start, text):
    t = int(start)
    if text.strip():
        print(f"[{t//3600:02}:{t//60%60:02}:{t%60:02}] {text.strip()}", flush=True)

if platform.machine() == "arm64" and platform.system() == "Darwin" and (Path(model) / "weights.npz").exists():
    import mlx_whisper
    data = mlx_whisper.transcribe(video, path_or_hf_repo=model, language=lang,
                                  verbose=None, condition_on_previous_text=False)
    for entry in data["segments"]:
        emit(entry["start"], entry["text"])
else:
    from faster_whisper import WhisperModel
    engine = WhisperModel(model, device="cpu", compute_type="int8", local_files_only=True)
    segments, _ = engine.transcribe(video, language=lang, vad_filter=True)
    for entry in segments:
        emit(entry.start, entry.text)

