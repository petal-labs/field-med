package msf

import (
	"context"
	"fmt"
	"strings"

	"github.com/petal-labs/cortex/v2/pkg/cortex"
	"github.com/petal-labs/cortex/v2/pkg/types"
)

// SampleStats summarizes what SeedSample created in Cortex.
type SampleStats struct {
	Collections   int
	Documents     int
	Entities      int
	Relationships int
	Skipped       bool
}

type sampleCollection struct {
	name        string
	description string
}

type sampleDoc struct {
	key        string
	collection string
	title      string
	section    string
	manual     string
	sourceURL  string
	content    string
	metadata   map[string]string
}

type sampleEntity struct {
	key     string
	name    string
	etype   types.EntityType
	aliases []string
	summary string
	docKeys []string
}

type sampleRel struct {
	from   string
	to     string
	rel    string
	desc   string
	weight float64
}

// SeedSample populates a small, clearly labeled educational reference dataset
// modeled on public Médecins Sans Frontières (MSF) clinical guidance concepts,
// along with explicit Cortex entities, aliases, and typed cross-manual
// relationships so Graph RAG works immediately out of the box without requiring
// external downloads or API keys.
//
// If collections already exist in namespace, SeedSample is a no-op unless force is true.
func SeedSample(ctx context.Context, client *cortex.Client, namespace string, force bool) (*SampleStats, error) {
	existing, _, err := client.Knowledge().ListCollections(ctx, namespace, "", 100)
	if err != nil {
		return nil, fmt.Errorf("list collections: %w", err)
	}
	if len(existing) > 0 && !force {
		return &SampleStats{Skipped: true}, nil
	}

	colSpecs := []sampleCollection{
		{name: "clinical-guidelines", description: "MSF Clinical Guidelines — Diagnosis & Treatment"},
		{name: "essential-drugs", description: "MSF Essential Drugs — Formulary & Dosing"},
		{name: "obstetric-care", description: "MSF Essential Obstetric & Newborn Care"},
		{name: "cholera-outbreak", description: "MSF Management of a Cholera Epidemic"},
		{name: "tuberculosis", description: "MSF Tuberculosis — Practical Guide"},
	}

	colIDs := make(map[string]string, len(colSpecs))
	for _, existingCol := range existing {
		colIDs[existingCol.Name] = existingCol.ID
	}

	createdCols := 0
	for _, spec := range colSpecs {
		if _, ok := colIDs[spec.name]; ok {
			continue
		}
		col, err := client.Knowledge().CreateCollection(ctx, namespace, cortex.CreateCollectionOpts{
			Name:         spec.name,
			Description:  spec.description,
			GraphEnabled: true,
		})
		if err != nil {
			return nil, fmt.Errorf("create collection %s: %w", spec.name, err)
		}
		colIDs[spec.name] = col.ID
		createdCols++
	}

	docs := []sampleDoc{
		// Scenario 1: SAM + Suspected Cholera
		{
			key:        "sam-general",
			collection: "clinical-guidelines",
			title:      "Severe Acute Malnutrition — Dehydration Management",
			manual:     "Clinical Guidelines",
			section:    "Ch. 1 · Severe Acute Malnutrition",
			sourceURL:  "https://medicalguidelines.msf.org/en",
			content: `In children with severe acute malnutrition (SAM, MUAC < 115 mm or bilateral pitting oedema), routine dehydration is managed with ReSoMal (Rehydration Solution for Malnutrition) orally or via nasogastric tube. Standard Oral Rehydration Salts (ORS) are normally avoided because of sodium load—EXCEPT in children with suspected cholera, who MUST receive standard low-osmolarity ORS instead of ReSoMal. Monitor respiratory rate, pulse, and oedema closely every 30 minutes for signs of fluid overload.`,
			metadata: map[string]string{
				"manual":        "Clinical Guidelines",
				"section":       "Ch. 1 · Severe Acute Malnutrition",
				"scenario":      "sam-cholera",
				"caution_title": "Important Protocol Override",
				"caution_tag":   "Cholera Exception Applies",
				"quick_choice":  "Standard low-osmolarity ORS",
				"quick_dosing":  "75 mmol/L Na+ (not ReSoMal)",
				"quick_watch":   "Check RR & pulse q30m for fluid overload",
			},
		},
		{
			key:        "cholera-sam",
			collection: "cholera-outbreak",
			title:      "Cholera in Severely Malnourished Children",
			manual:     "Management of a Cholera Epidemic",
			section:    "Ch. 5 · Special Populations (SAM)",
			sourceURL:  "https://medicalguidelines.msf.org/en",
			content: `ReSoMal does not contain enough sodium (45 mmol/L) to replace high-output cholera watery stool losses. In a child with severe acute malnutrition and suspected cholera, override the routine ReSoMal protocol and administer standard low-osmolarity ORS (75 mmol/L Na+). For severe dehydration with shock, use Ringer Lactate IV adapted for SAM with tighter reassessment intervals, blood glucose checks, and warmth maintenance.`,
			metadata: map[string]string{
				"manual":   "Management of a Cholera Epidemic",
				"section":  "Ch. 5 · Special Populations (SAM)",
				"scenario": "sam-cholera",
			},
		},
		{
			key:        "drugs-ors-resomal",
			collection: "essential-drugs",
			title:      "Oral Rehydration Salts (ORS) and ReSoMal Monograph",
			manual:     "Essential Drugs",
			section:    "ORS & ReSoMal Monograph",
			sourceURL:  "https://medicalguidelines.msf.org/en",
			content: `Low-osmolarity Oral Rehydration Salts (ORS, 245 mOsm/L) provide 75 mmol/L sodium and 20 mmol/L potassium. ReSoMal provides 45 mmol/L sodium and 40 mmol/L potassium specifically for non-cholera severe acute malnutrition dehydration. Cross-reference: in suspected cholera with SAM, standard low-osmolarity ORS replaces ReSoMal.`,
			metadata: map[string]string{
				"manual":   "Essential Drugs",
				"section":  "ORS & ReSoMal Monograph",
				"scenario": "sam-cholera",
			},
		},

		// Scenario 2: Severe Malaria in 1st-Trimester Pregnancy
		{
			key:        "malaria-severe",
			collection: "clinical-guidelines",
			title:      "Severe Malaria — Parenteral Artesunate",
			manual:     "Clinical Guidelines",
			section:    "Ch. 6 · Severe Malaria",
			sourceURL:  "https://medicalguidelines.msf.org/en",
			content: `Parenteral Artesunate IV (or IM) is the first-line treatment for severe malaria in adults, children, and pregnant women in ALL trimesters—including the first trimester. Administer 2.4 mg/kg at H0, H12, and H24, then once every 24 hours for at least 24 hours before stepping down to a full 3-day oral ACT course once the patient tolerates oral medication.`,
			metadata: map[string]string{
				"manual":        "Clinical Guidelines",
				"section":       "Ch. 6 · Severe Malaria",
				"scenario":      "malaria-preg",
				"caution_title": "Trimester Safety & Maternal Priority",
				"caution_tag":   "All Trimesters Indicated",
				"quick_choice":  "Artesunate IV (or IM)",
				"quick_dosing":  "2.4 mg/kg at 0h, 12h, 24h, q24h",
				"quick_watch":   "Blood glucose, Hb & pulmonary oedema",
			},
		},
		{
			key:        "drugs-artesunate",
			collection: "essential-drugs",
			title:      "Artesunate Injectable Monograph",
			manual:     "Essential Drugs",
			section:    "Artesunate Injectable Monograph",
			sourceURL:  "https://medicalguidelines.msf.org/en",
			content: `Artesunate 60 mg powder for injection: reconstitute with 1 mL sodium bicarbonate 5% solvent, then dilute with 5 mL NaCl 0.9% for slow IV injection (or 2 mL NaCl 0.9% for IM injection). Recommended in all trimesters of pregnancy for severe P. falciparum malaria because maternal survival takes priority.`,
			metadata: map[string]string{
				"manual":   "Essential Drugs",
				"section":  "Artesunate Injectable Monograph",
				"scenario": "malaria-preg",
			},
		},
		{
			key:        "ob-malaria",
			collection: "obstetric-care",
			title:      "Malaria in Pregnancy — Monitoring & Complications",
			manual:     "Essential Obstetric & Newborn Care",
			section:    "Ch. 4 · Malaria in Pregnancy",
			sourceURL:  "https://medicalguidelines.msf.org/en",
			content: `Pregnant women with severe malaria face acute risk of hypoglycaemia, severe anaemia, and acute pulmonary oedema. Check blood glucose immediately on admission and routinely during therapy, measure haemoglobin, avoid fluid overload, and monitor foetal heart rate and uterine contractions.`,
			metadata: map[string]string{
				"manual":   "Essential Obstetric & Newborn Care",
				"section":  "Ch. 4 · Malaria in Pregnancy",
				"scenario": "malaria-preg",
			},
		},

		// Scenario 3: Pregnant HIV/TB Co-Infection (DTG + Rifampicin)
		{
			key:        "ob-hiv-pmtct",
			collection: "obstetric-care",
			title:      "HIV Antiretroviral Therapy in Pregnancy (PMTCT)",
			manual:     "Essential Obstetric & Newborn Care",
			section:    "PMTCT · First-Line ART",
			sourceURL:  "https://medicalguidelines.msf.org/en",
			content: `Screen every HIV-positive pregnant patient for active tuberculosis at first antenatal contact. The preferred first-line antiretroviral regimen for pregnant and breastfeeding women is fixed-dose tenofovir/lamivudine/dolutegravir (TDF/3TC/DTG), one tablet once daily. For women co-infected with TB receiving rifampicin, keep TDF/3TC/DTG and add an additional 50 mg dolutegravir dose 12 hours later.`,
			metadata: map[string]string{
				"manual":        "Essential Obstetric & Newborn Care",
				"section":       "PMTCT · First-Line ART",
				"scenario":      "hiv-tb-preg",
				"caution_title": "Drug-Drug Interaction Adjustment",
				"caution_tag":   "Rifampicin Lowers DTG Levels",
				"quick_choice":  "TDF/3TC/DTG + 50 mg DTG @ 12h",
				"quick_dosing":  "Extra 50 mg DTG 12h after FDC",
				"quick_watch":   "Continue booster +2 weeks post-rifampicin",
			},
		},
		{
			key:        "tb-hiv-regimen",
			collection: "tuberculosis",
			title:      "HIV/TB Co-Infection — Rifampicin & Dolutegravir Dosing",
			manual:     "Tuberculosis Guide",
			section:    "HIV/TB Co-Infection Regimens",
			sourceURL:  "https://medicalguidelines.msf.org/en",
			content: `When rifampicin-based antituberculosis therapy is co-administered with dolutegravir (DTG), rifampicin induces hepatic metabolism and lowers DTG exposure. Double the dolutegravir dose by administering an extra DTG 50 mg tablet 12 hours after the daily TDF/3TC/DTG fixed-dose combination throughout rifampicin therapy.`,
			metadata: map[string]string{
				"manual":   "Tuberculosis Guide",
				"section":  "HIV/TB Co-Infection Regimens",
				"scenario": "hiv-tb-preg",
			},
		},
		{
			key:        "drugs-dtg",
			collection: "essential-drugs",
			title:      "Dolutegravir (DTG) Monograph — Rifampicin Interaction",
			manual:     "Essential Drugs",
			section:    "Dolutegravir Monograph",
			sourceURL:  "https://medicalguidelines.msf.org/en",
			content: `Dolutegravir (DTG) 50 mg tablets: standard adult and pregnancy dose is 50 mg once daily. Drug interaction: rifampicin decreases dolutegravir plasma concentrations; administer DTG 50 mg twice daily (an extra 50 mg tablet 12 hours after TDF/3TC/DTG) and continue the extra dose for 2 weeks after stopping rifampicin.`,
			metadata: map[string]string{
				"manual":   "Essential Drugs",
				"section":  "Dolutegravir Monograph",
				"scenario": "hiv-tb-preg",
			},
		},
	}

	docChunkIDs := make(map[string]string, len(docs))
	for _, d := range docs {
		colID := colIDs[d.collection]
		res, err := client.Knowledge().Ingest(ctx, namespace, colID, d.content, &cortex.IngestOpts{
			Title:       d.title,
			Source:      d.sourceURL,
			ContentType: "text/markdown",
			Metadata:    d.metadata,
			ChunkConfig: &types.ChunkConfig{
				Strategy:  "paragraph",
				MaxTokens: 512,
				Overlap:   0,
			},
		})
		if err != nil {
			return nil, fmt.Errorf("ingest sample %s: %w", d.key, err)
		}

		// Locate the stored chunk ID for this document so entity mentions link directly into Graph RAG PPR.
		chunkID, err := findChunkIDForDoc(ctx, client, namespace, colID, res.DocumentID, d.title)
		if err == nil && chunkID != "" {
			docChunkIDs[d.key] = chunkID
		}
	}

	entities := []sampleEntity{
		{
			key: "sam", name: "Severe Acute Malnutrition", etype: types.EntityTypeConcept,
			aliases: []string{"SAM", "malnourished child"},
			summary: "Severe acute malnutrition in children (MUAC < 115 mm or bilateral oedema).",
			docKeys: []string{"sam-general", "cholera-sam", "drugs-ors-resomal"},
		},
		{
			key: "resomal", name: "ReSoMal", etype: types.EntityTypeProduct,
			aliases: []string{"Rehydration Solution for Malnutrition"},
			summary: "Low-sodium (45 mmol/L) oral rehydration solution for non-cholera SAM dehydration.",
			docKeys: []string{"sam-general", "cholera-sam", "drugs-ors-resomal"},
		},
		{
			key: "ors", name: "Standard ORS", etype: types.EntityTypeProduct,
			aliases: []string{"ORS", "Oral Rehydration Salts", "low-osmolarity ORS"},
			summary: "Standard low-osmolarity Oral Rehydration Salts (75 mmol/L Na+).",
			docKeys: []string{"sam-general", "cholera-sam", "drugs-ors-resomal"},
		},
		{
			key: "cholera", name: "Suspected Cholera", etype: types.EntityTypeConcept,
			aliases: []string{"cholera", "acute watery diarrhoea"},
			summary: "High-output watery diarrhoea requiring standard ORS sodium replacement even in SAM.",
			docKeys: []string{"sam-general", "cholera-sam", "drugs-ors-resomal"},
		},
		{
			key: "severe-malaria", name: "Severe Malaria", etype: types.EntityTypeConcept,
			aliases: []string{"complicated malaria", "severe P. falciparum"},
			summary: "Life-threatening malaria requiring urgent parenteral artesunate.",
			docKeys: []string{"malaria-severe", "drugs-artesunate", "ob-malaria"},
		},
		{
			key: "artesunate", name: "Artesunate IV", etype: types.EntityTypeProduct,
			aliases: []string{"artesunate", "parenteral artesunate"},
			summary: "First-line IV/IM antimalarial (2.4 mg/kg) across all trimesters of pregnancy.",
			docKeys: []string{"malaria-severe", "drugs-artesunate"},
		},
		{
			key: "pregnancy-t1", name: "First-Trimester Pregnancy", etype: types.EntityTypeConcept,
			aliases: []string{"first trimester pregnancy", "pregnant"},
			summary: "Early pregnancy population with elevated hypoglycaemia and anaemia risk in severe malaria.",
			docKeys: []string{"malaria-severe", "drugs-artesunate", "ob-malaria", "ob-hiv-pmtct"},
		},
		{
			key: "hypoglycaemia", name: "Hypoglycaemia & Severe Anaemia", etype: types.EntityTypeConcept,
			aliases: []string{"hypoglycaemia", "pulmonary oedema"},
			summary: "Critical obstetric complications requiring immediate glucose and Hb monitoring.",
			docKeys: []string{"ob-malaria"},
		},
		{
			key: "dtg", name: "Dolutegravir", etype: types.EntityTypeProduct,
			aliases: []string{"DTG", "TDF/3TC/DTG"},
			summary: "First-line HIV integrase inhibitor requiring +50 mg 12-hour booster with rifampicin.",
			docKeys: []string{"ob-hiv-pmtct", "tb-hiv-regimen", "drugs-dtg"},
		},
		{
			key: "rifampicin", name: "Rifampicin", etype: types.EntityTypeProduct,
			aliases: []string{"TB therapy", "tuberculosis treatment"},
			summary: "Core first-line TB antibiotic that induces hepatic metabolism of dolutegravir.",
			docKeys: []string{"ob-hiv-pmtct", "tb-hiv-regimen", "drugs-dtg"},
		},
	}

	entIDs := make(map[string]string, len(entities))
	for _, spec := range entities {
		res, err := client.Entity().Create(ctx, namespace, spec.name, spec.etype, &cortex.EntityCreateOpts{
			Aliases: spec.aliases,
			Summary: spec.summary,
		})
		if err != nil {
			return nil, fmt.Errorf("create entity %s: %w", spec.name, err)
		}
		entIDs[spec.key] = res.Entity.ID
		for _, dk := range spec.docKeys {
			if chunkID, ok := docChunkIDs[dk]; ok {
				_ = client.Entity().RecordMention(ctx, namespace, res.Entity.ID, "knowledge", chunkID, &cortex.EntityMentionOpts{
					Context: spec.summary,
				})
			}
		}
	}

	rels := []sampleRel{
		{from: "sam", to: "resomal", rel: "treated_with", desc: "Routine SAM dehydration is treated with ReSoMal", weight: 0.96},
		{from: "sam", to: "ors", rel: "contraindicates", desc: "Routine SAM avoids standard ORS due to sodium load", weight: 0.97},
		{from: "cholera", to: "ors", rel: "overrides_to", desc: "Suspected cholera in SAM overrides ReSoMal to standard low-osmolarity ORS", weight: 0.98},
		{from: "cholera", to: "resomal", rel: "insufficient_sodium", desc: "ReSoMal lacks enough sodium for cholera stool losses", weight: 0.95},
		{from: "severe-malaria", to: "artesunate", rel: "first_line_tx", desc: "Artesunate IV/IM 2.4 mg/kg is first-line treatment", weight: 0.98},
		{from: "artesunate", to: "pregnancy-t1", rel: "indicated_all_trimesters", desc: "Artesunate IV is indicated in all trimesters including 1st trimester", weight: 0.96},
		{from: "pregnancy-t1", to: "hypoglycaemia", rel: "requires_monitoring", desc: "Monitor blood glucose, haemoglobin, and pulmonary oedema closely", weight: 0.94},
		{from: "rifampicin", to: "dtg", rel: "lowers_levels_of", desc: "Rifampicin induces metabolism and lowers dolutegravir exposure", weight: 0.97},
		{from: "pregnancy-t1", to: "dtg", rel: "first_line_art", desc: "TDF/3TC/DTG is preferred ART in pregnancy (+50 mg DTG at 12h with rifampicin)", weight: 0.96},
	}

	for _, r := range rels {
		_, err := client.Entity().AddRelationship(ctx, namespace, entIDs[r.from], entIDs[r.to], r.rel, &cortex.RelationshipOpts{
			Description: r.desc,
			Confidence:  r.weight,
		})
		if err != nil {
			return nil, fmt.Errorf("add relationship %s->%s: %w", r.from, r.to, err)
		}
	}

	return &SampleStats{
		Collections:   createdCols,
		Documents:     len(docs),
		Entities:      len(entities),
		Relationships: len(rels),
	}, nil
}

func findChunkIDForDoc(ctx context.Context, client *cortex.Client, namespace, colID, docID, title string) (string, error) {
	// Search with the first distinctive word from the title via FTS5 text mode.
	words := strings.Fields(title)
	query := title
	if len(words) > 3 {
		query = strings.Join(words[:3], " ")
	}
	res, err := client.Knowledge().Search(ctx, namespace, query, &cortex.KnowledgeSearchOpts{
		CollectionID: &colID,
		SearchMode:   cortex.SearchModeText,
		TopK:         10,
	})
	if err != nil {
		return "", err
	}
	for _, item := range res.Results {
		if item.Chunk != nil && item.Chunk.DocumentID == docID {
			return item.Chunk.ID, nil
		}
	}
	return "", fmt.Errorf("chunk not found for document %s", docID)
}
