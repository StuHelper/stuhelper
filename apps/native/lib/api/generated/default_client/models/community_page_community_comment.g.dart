// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_page_community_comment.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityPageCommunityComment _$CommunityPageCommunityCommentFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return CommunityPageCommunityComment(
    items: (json['items'] as List<dynamic>)
        .map((e) => CommunityComment.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$CommunityPageCommunityCommentToJson(
  CommunityPageCommunityComment instance,
) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_cursor': ?instance.nextCursor,
};
