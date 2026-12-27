import '../../api/generated/api.dart';

const ratingDimensions = [
  'recommendation',
  'quality',
  'difficulty',
  'workload',
  'grading',
];

// Eligibility is determined by the server, including when reviews have no scores.
Map<String, int>? ratingLevels(ReviewSummary? summary) {
  if (summary == null) return null;
  final recommendation = switch (summary.recommendation) {
    ReviewSummaryRecommendation.unrated => null,
    ReviewSummaryRecommendation.notRecommended => 2,
    ReviewSummaryRecommendation.average => 3,
    ReviewSummaryRecommendation.recommended => 4,
    ReviewSummaryRecommendation.stronglyRecommended => 5,
  };
  if (recommendation == null) return null;
  final scores = summary.averages;
  return {
    'recommendation': recommendation,
    'quality': scores.quality.round(),
    'difficulty': scores.difficulty.round(),
    'workload': scores.workload.round(),
    'grading': scores.grading.round(),
  };
}
