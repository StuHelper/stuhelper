// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'content_policy_decision.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ContentPolicyDecision _$ContentPolicyDecisionFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'matches', 'reason', 'rule'],
    requiredKeys: const ['action', 'matches', 'reason'],
    disallowNullValues: const ['action', 'matches', 'reason', 'rule'],
  );
  return ContentPolicyDecision(
    action: ContentPolicyDecision._read_action(json['action']),
    matches: (json['matches'] as List<dynamic>)
        .map((e) => ContentPolicyEntry.fromJson(e as Map<String, dynamic>))
        .toList(),
    reason: ContentPolicyDecision._read_reason(json['reason']),
    rule: json['rule'] == null
        ? null
        : ContentPolicyEntry.fromJson(json['rule'] as Map<String, dynamic>),
  );
}

Map<String, dynamic> _$ContentPolicyDecisionToJson(
  ContentPolicyDecision instance,
) => <String, dynamic>{
  'action': ?ContentPolicyDecision._write_action(instance.action),
  'matches': instance.matches.map((e) => e.toJson()).toList(),
  'reason': ?ContentPolicyDecision._write_reason(instance.reason),
  'rule': ?instance.rule?.toJson(),
};
