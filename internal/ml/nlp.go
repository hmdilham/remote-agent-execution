package ml

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// stopWords for Bahasa Indonesia and English
var stopWords = map[string]bool{
	// English
	"the": true, "a": true, "an": true, "is": true, "are": true, "was": true,
	"were": true, "be": true, "been": true, "being": true, "have": true,
	"has": true, "had": true, "do": true, "does": true, "did": true,
	"will": true, "would": true, "could": true, "should": true, "may": true,
	"might": true, "shall": true, "can": true, "to": true, "of": true,
	"in": true, "on": true, "at": true, "for": true, "with": true, "by": true,
	"from": true, "all": true, "and": true, "or": true, "but": true, "not": true,
	"please": true, "run": true, "execute": true, "make": true,
	// Bahasa Indonesia
	"saya": true, "aku": true, "kamu": true, "dia": true, "kami": true,
	"kita": true, "mereka": true, "yang": true, "ini": true, "itu": true,
	"dan": true, "atau": true, "di": true, "ke": true, "dari": true,
	"untuk": true, "dengan": true, "pada": true, "adalah": true, "ada": true,
	"tidak": true, "bisa": true, "akan": true, "sudah": true, "belum": true,
}

// Tokenize splits text into normalized tokens
func Tokenize(text string) []string {
	text = strings.ToLower(text)
	var tokens []string
	var current strings.Builder

	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			current.WriteRune(r)
		} else {
			if current.Len() > 0 {
				tok := current.String()
				if !stopWords[tok] && len(tok) > 1 {
					tokens = append(tokens, tok)
				}
				current.Reset()
			}
		}
	}
	if current.Len() > 0 {
		tok := current.String()
		if !stopWords[tok] && len(tok) > 1 {
			tokens = append(tokens, tok)
		}
	}
	return tokens
}

// TFIDFVector computes a TF-IDF vector for a document given a corpus
type TFIDFVector map[string]float64

// ComputeTFIDF computes TF-IDF vectors for all documents
func ComputeTFIDF(documents [][]string) []TFIDFVector {
	n := len(documents)
	if n == 0 {
		return nil
	}

	// Compute document frequency
	df := make(map[string]int)
	for _, doc := range documents {
		seen := make(map[string]bool)
		for _, tok := range doc {
			if !seen[tok] {
				df[tok]++
				seen[tok] = true
			}
		}
	}

	vectors := make([]TFIDFVector, n)
	for i, doc := range documents {
		vec := make(TFIDFVector)
		// Term frequency
		tf := make(map[string]int)
		for _, tok := range doc {
			tf[tok]++
		}
		for tok, count := range tf {
			tfScore := float64(count) / float64(len(doc))
			idfScore := math.Log(float64(n+1) / float64(df[tok]+1))
			vec[tok] = tfScore * idfScore
		}
		vectors[i] = vec
	}
	return vectors
}

// CosineSimilarity computes cosine similarity between two TF-IDF vectors
func CosineSimilarity(a, b TFIDFVector) float64 {
	var dot, normA, normB float64
	for k, va := range a {
		dot += va * b[k]
		normA += va * va
	}
	for _, vb := range b {
		normB += vb * vb
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

// IntentMatch represents a matched intent with similarity score
type IntentMatch struct {
	Phrase     string
	Command    string
	HostOS     string
	Similarity float64
	Frequency  int
}

// NLPEngine handles intent recognition
type NLPEngine struct {
	intents []storedIntent
}

type storedIntent struct {
	phrase    string
	command   string
	hostOS    string
	tokens    []string
	frequency int
}

// NewNLPEngine creates a new NLP engine
func NewNLPEngine() *NLPEngine {
	return &NLPEngine{}
}

// LoadIntents loads known intents into the engine
func (e *NLPEngine) LoadIntents(phrases []string, commands []string, hostOSes []string, frequencies []int) {
	e.intents = nil
	for i, phrase := range phrases {
		cmd := ""
		if i < len(commands) {
			cmd = commands[i]
		}
		os := ""
		if i < len(hostOSes) {
			os = hostOSes[i]
		}
		freq := 1
		if i < len(frequencies) {
			freq = frequencies[i]
		}
		e.intents = append(e.intents, storedIntent{
			phrase:    phrase,
			command:   cmd,
			hostOS:    os,
			tokens:    Tokenize(phrase),
			frequency: freq,
		})
	}
}

// Match finds the best matching intent for a user query
func (e *NLPEngine) Match(query string, hostOS string, topN int) []IntentMatch {
	if len(e.intents) == 0 {
		return nil
	}

	queryTokens := Tokenize(query)
	if len(queryTokens) == 0 {
		return nil
	}

	// Build corpus for TF-IDF
	corpus := [][]string{queryTokens}
	for _, intent := range e.intents {
		corpus = append(corpus, intent.tokens)
	}

	vectors := ComputeTFIDF(corpus)
	queryVec := vectors[0]

	var matches []IntentMatch
	for i, intent := range e.intents {
		// Filter by OS if specified
		if hostOS != "" && intent.hostOS != "" && intent.hostOS != hostOS {
			continue
		}
		sim := CosineSimilarity(queryVec, vectors[i+1])
		if sim > 0.1 { // threshold
			matches = append(matches, IntentMatch{
				Phrase:     intent.phrase,
				Command:    intent.command,
				HostOS:     intent.hostOS,
				Similarity: sim,
				Frequency:  intent.frequency,
			})
		}
	}

	// Sort by similarity * frequency (boost frequently used intents)
	sort.Slice(matches, func(i, j int) bool {
		scoreI := matches[i].Similarity * math.Log(float64(matches[i].Frequency+1)+1)
		scoreJ := matches[j].Similarity * math.Log(float64(matches[j].Frequency+1)+1)
		return scoreI > scoreJ
	})

	if topN > 0 && len(matches) > topN {
		matches = matches[:topN]
	}
	return matches
}

// ExtractKeywords extracts important keywords from a query
func ExtractKeywords(query string) []string {
	tokens := Tokenize(query)
	// Deduplicate
	seen := make(map[string]bool)
	var keywords []string
	for _, tok := range tokens {
		if !seen[tok] {
			keywords = append(keywords, tok)
			seen[tok] = true
		}
	}
	return keywords
}
