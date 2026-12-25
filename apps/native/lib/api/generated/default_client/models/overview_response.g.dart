// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'overview_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OverviewResponse _$OverviewResponseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['capabilities', 'cards', 'oldest_pending_at'],
    requiredKeys: const ['capabilities', 'cards'],
    disallowNullValues: const ['capabilities', 'cards', 'oldest_pending_at'],
  );
  return OverviewResponse(
    capabilities: (json['capabilities'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    cards: (json['cards'] as List<dynamic>)
        .map((e) => OverviewCard.fromJson(e as Map<String, dynamic>))
        .toList(),
    oldestPendingAt: OverviewResponse._read_oldestPendingAt(
      json['oldest_pending_at'],
    ),
  );
}

Map<String, dynamic> _$OverviewResponseToJson(OverviewResponse instance) =>
    <String, dynamic>{
      'capabilities': instance.capabilities,
      'cards': instance.cards.map((e) => e.toJson()).toList(),
      'oldest_pending_at': ?OverviewResponse._write_oldestPendingAt(
        instance.oldestPendingAt,
      ),
    };
