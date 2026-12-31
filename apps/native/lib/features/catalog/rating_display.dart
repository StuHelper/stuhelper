import '../../api/generated/api.dart';

const ratingDimensions = [
  'recommendation',
  'quality',
  'difficulty',
  'workload',
  'grading',
];

// The server verdict gates both the overall and per-term comparisons.
// The client never derives a verdict or an average from review samples.
Map<String, num>? ratingScores(ReviewSummary? summary, {ReviewTrend? term}) {
  if (summary == null ||
      summary.recommendation == ReviewSummaryRecommendation.unrated ||
      summary.ratedCount <= 0 ||
      summary.reviewCount <= 0 ||
      term != null) {
    return null;
  }
  final scores = summary.averages;
  final values = {
    'recommendation': scores.recommendation,
    'quality': scores.quality,
    'difficulty': scores.difficulty,
    'workload': scores.workload,
    'grading': scores.grading,
  };
  return values.values.every((v) => v >= 1 && v <= 5) ? values : null;
}

Map<String, int>? ratingLevels(ReviewSummary? summary) {
  final scores = ratingScores(summary);
  if (scores == null) return null;
  final recommendation = switch (summary!.recommendation) {
    ReviewSummaryRecommendation.unrated => null,
    ReviewSummaryRecommendation.notRecommended => 2,
    ReviewSummaryRecommendation.average => 3,
    ReviewSummaryRecommendation.recommended => 4,
    ReviewSummaryRecommendation.stronglyRecommended => 5,
  };
  if (recommendation == null) return null;
  return {
    'recommendation': recommendation,
    for (final key in ratingDimensions.skip(1)) key: scores[key]!.round(),
  };
}

// A trend has no eligibility verdict. Callers must supply the individual
// term summary when showing a recommendation.
Map<String, int>? termLevels(
  ReviewSummary? summary,
  ReviewTrend? term, {
  ReviewSummary? termSummary,
}) {
  if (term == null ||
      summary == null ||
      termSummary?.targetId != summary.targetId ||
      termSummary?.targetKind != summary.targetKind) {
    return null;
  }
  return ratingLevels(termSummary);
}
