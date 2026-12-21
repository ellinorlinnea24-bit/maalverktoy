// ocr: read page images with Apple Vision (Nynorsk model).
// usage: ocr --langs
//        ocr <image> [more images…]
// Output, one line of text per row, tab-separated:
//   file  minX  minY  maxY  height  text
// Coordinates are 0…1 with y counted from the top of the page.
import Foundation
import Vision
import AppKit

// Vision request set up for accurate Norwegian text.
func makeRequest() -> VNRecognizeTextRequest {
    let r = VNRecognizeTextRequest()
    r.recognitionLevel = .accurate
    r.usesLanguageCorrection = true
    r.recognitionLanguages = ["nn-NO", "nb-NO"]
    r.automaticallyDetectsLanguage = false
    return r
}

func warn(_ s: String) {
    FileHandle.standardError.write((s + "\n").data(using: .utf8)!)
}

func f(_ v: CGFloat) -> String { String(format: "%.4f", Double(v)) }

let args = Array(CommandLine.arguments.dropFirst())
if args.first == "--langs" {
    let langs = try makeRequest().supportedRecognitionLanguages()
    print(langs.joined(separator: " "))
    exit(0)
}

for path in args {
    guard let img = NSImage(contentsOfFile: path),
          let cg = img.cgImage(forProposedRect: nil, context: nil,
                               hints: nil) else {
        warn("cannot read \(path)")
        continue
    }
    let req = makeRequest()
    do {
        try VNImageRequestHandler(cgImage: cg).perform([req])
    } catch {
        warn("\(path): \(error)")
        continue
    }
    let name = (path as NSString).lastPathComponent
    for o in req.results ?? [] {
        guard let s = o.topCandidates(1).first?.string else { continue }
        let b = o.boundingBox  // Vision: y from the bottom
        let top = 1 - b.maxY, bottom = 1 - b.minY
        let clean = s.replacingOccurrences(of: "\t", with: " ")
        print([name, f(b.minX), f(top), f(bottom), f(b.height), clean]
            .joined(separator: "\t"))
    }
}
