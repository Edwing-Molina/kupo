import { useEffect, useId, useRef, useState } from 'react';
import { Html5Qrcode } from 'html5-qrcode';
import { Camera, CameraOff } from 'lucide-react';

interface QRScannerProps {
  onScan: (decodedText: string) => void;
}

export function QRScanner({ onScan }: QRScannerProps) {
  const containerId = useId().replace(/:/g, '');
  const scannerRef = useRef<Html5Qrcode | null>(null);
  const [active, setActive] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const stopScanner = async () => {
    const inst = scannerRef.current;
    scannerRef.current = null;
    if (inst) {
      try {
        if (inst.isScanning) {
          await inst.stop();
        }
        inst.clear();
      } catch {
        // Ignorar errores de limpieza al desmontar
      }
    }
    setActive(false);
  };

  useEffect(() => {
    return () => {
      void stopScanner();
    };
  }, []);

  const startScanner = async () => {
    setError(null);
    try {
      const scanner = new Html5Qrcode(containerId);
      scannerRef.current = scanner;
      setActive(true);
      await scanner.start(
        { facingMode: 'environment' },
        { fps: 10, qrbox: { width: 220, height: 220 } },
        (decodedText) => {
          onScan(decodedText.trim());
          void stopScanner();
        },
        () => {
          // Frame sin QR; ignorar ruido continuo
        },
      );
    } catch {
      await stopScanner();
      setError('No se pudo acceder a la cámara (requiere HTTPS o localhost). Usa la búsqueda por teléfono.');
    }
  };

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <span className="text-sm font-medium text-slate-700">Escáner QR de cámara</span>
        {!active ? (
          <button
            type="button"
            onClick={startScanner}
            className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-indigo-700 cursor-pointer"
          >
            <Camera className="h-4 w-4" />
            Abrir cámara
          </button>
        ) : (
          <button
            type="button"
            onClick={stopScanner}
            className="inline-flex items-center gap-1.5 rounded-lg bg-slate-200 px-3 py-1.5 text-sm font-medium text-slate-800 hover:bg-slate-300 cursor-pointer"
          >
            <CameraOff className="h-4 w-4" />
            Cerrar cámara
          </button>
        )}
      </div>

      <div
        id={containerId}
        className={`overflow-hidden rounded-xl border border-slate-200 bg-slate-900 ${active ? 'min-h-64' : 'hidden'}`}
      />

      {error && (
        <p className="rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-800 border border-amber-200">
          {error}
        </p>
      )}
    </div>
  );
}
