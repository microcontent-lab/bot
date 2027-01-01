# Сайдкар озвучки Silero — маленькая программа рядом с ботом.
# Воркер ходит сюда по HTTP: POST /say {"text": "фраза"} → WAV-байты; GET /healthz → "ok".
# Голос можно менять на каждый запрос, не перезапуская: {"text": "...", "voice": "eugene"}.
#
# Запуск:  python serve.py                          (порт 634, голос baya)
#          python serve.py --port 634 --voice baya
# Первый запуск скачает модель из интернета (~100 МБ) — включи VPN.
# Голоса v4_ru: aidar, baya, kseniya, xenia, eugene. baya — женский рассказчик.
#
# Установка окружения — см. README проекта, раздел «Озвучка».

import argparse
import io
import json
import wave
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import torch

SAMPLE_RATE = 24000  # частота модели Silero v4


def load_model():
    """Грузим модель Silero; при первом запуске она скачается и останется в кеше."""
    print("грузим модель Silero (первый раз скачается из интернета)...", flush=True)
    model, _ = torch.hub.load(
        "snakers4/silero-models",
        "silero_tts",
        language="ru",
        speaker="v4_ru",
        # Новый torch спрашивает «доверяешь ли репозиторию» — отвечаем сразу,
        # иначе в фоне программа падает, не дождавшись ответа человека.
        trust_repo="snakers4/silero-models",
    )
    print("модель готова", flush=True)
    return model


def wav_bytes(audio):
    """Превращаем числовой ряд модели в WAV-байты: один канал, 16 бит."""
    buf = io.BytesIO()
    with wave.open(buf, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(SAMPLE_RATE)
        samples = (audio.numpy() * 32767).astype("int16")
        w.writeframes(samples.tobytes())
    return buf.getvalue()


def make_handler(model, voice):
    """Собирает обработчик HTTP-запросов с уже загруженной моделью."""

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path == "/healthz":
                body = b"ok"
                self.send_response(200)
                self.send_header("Content-Type", "text/plain; charset=utf-8")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
            else:
                self.send_error(404, "нет такой страницы")

        def do_POST(self):
            if self.path != "/say":
                self.send_error(404, "нет такой страницы")
                return
            try:
                length = int(self.headers.get("Content-Length", 0))
                req = json.loads(self.rfile.read(length))
            except (ValueError, UnicodeDecodeError):
                self.send_error(400, "тело запроса — не JSON")
                return
            text = str(req.get("text", "")).strip()
            if not text:
                self.send_error(400, "пустой текст")
                return
            # Голос из запроса перекрывает голос по умолчанию: можно слушать разных,
            # не перезапуская сайдкар.
            speaker = str(req.get("voice", "")).strip() or voice
            try:
                audio = model.apply_tts(
                    text=text,
                    speaker=speaker,
                    sample_rate=SAMPLE_RATE,
                    put_accent=True,
                    put_yo=True,
                )
            except Exception as exc:  # модель может подавиться странной фразой
                self.send_error(400, "модель не осилила фразу: %s" % exc)
                return
            body = wav_bytes(audio)
            self.send_response(200)
            self.send_header("Content-Type", "audio/wav")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, fmt, *args):
            print(self.address_string(), fmt % args, flush=True)

    return Handler


def main():
    parser = argparse.ArgumentParser(description="Сайдкар озвучки Silero")
    parser.add_argument("--port", type=int, default=634)
    parser.add_argument(
        "--voice",
        default="baya",
        choices=["aidar", "baya", "kseniya", "xenia", "eugene"],
    )
    args = parser.parse_args()
    model = load_model()
    server = ThreadingHTTPServer(("127.0.0.1", args.port), make_handler(model, args.voice))
    print("озвучка слушает http://127.0.0.1:%d, голос %s" % (args.port, args.voice), flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
